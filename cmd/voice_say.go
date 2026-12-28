package cmd

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"

	"github.com/charmbracelet/log"

	"github.com/blacktop/mcp-tts/internal/playback"
)

const voiceSayBinary = "voice-say"

// voiceSayHelpTimeout bounds the one-time look at voice-say's options.
const voiceSayHelpTimeout = 5 * time.Second

var (
	voiceSayLookPath = exec.LookPath
	// voiceSayHelp returns what voice-say prints for --help. A variable so tests
	// can stand in for the binary.
	voiceSayHelp = func(ctx context.Context, path string) ([]byte, error) {
		return exec.CommandContext(ctx, path, "--help").CombinedOutput()
	}
	turnPlayer = sync.OnceValue(func() string {
		if path := voiceSayPath(); path != "" && inspectVoiceSay(path).takesTurns {
			return path
		}
		return ""
	})
	voiceTurns  voiceTurnQueue
	errTurnBusy = errors.New("speech is busy: Voice has one pending request; cannot queue a second")
)

func useVoiceTurns() bool {
	if !sequentialTTS {
		return false
	}
	mode, _ := sessionModeFn()
	return mode == sessionAqua
}

// Voice can grant only one turn at a time. Hand off to the next caller
// directly, without accumulating a backlog of processes or audio files.
type voiceTurnQueue struct {
	next     sync.Mutex
	previous <-chan struct{}
}

// startReserved consumes the caller's reservation of next. Reserve before
// creating a supervisor or preparing the audio for the child.
func (q *voiceTurnQueue) startReserved(
	ctx context.Context, launch func() (*playback.Proc, error),
) (*playback.Proc, error) {
	defer q.next.Unlock()
	if q.previous != nil {
		select {
		case <-q.previous:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-serverCtx.Done():
			return nil, serverCtx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := serverCtx.Err(); err != nil {
		return nil, err
	}
	proc, err := launch()
	if err == nil {
		// Wait may return before an unkillable child is reaped.
		q.previous = proc.Done()
	}
	return proc, err
}

// voiceSay is an installed voice-say and the options that not every release has.
type voiceSay struct {
	path string
	// acceptsVolume is false for releases that reject --volume and play at full
	// level.
	acceptsVolume bool
	// takesTurns reports a voice-say that lets the Voice app decide when it
	// speaks: after other speech, never during a dictation, and again from the
	// start if a dictation interrupts it. Its --play option does so for a clip.
	takesTurns bool
}

func inspectVoiceSay(path string) voiceSay {
	ctx, cancel := context.WithTimeout(context.Background(), voiceSayHelpTimeout)
	defer cancel()
	help, err := voiceSayHelp(ctx, path)
	if err != nil {
		log.Warn("Could not read voice-say --help; assuming an old release", "path", path, "error", err)
		return voiceSay{path: path}
	}
	found := voiceSay{
		path:          path,
		acceptsVolume: bytes.Contains(help, []byte("--volume")),
		takesTurns:    bytes.Contains(help, []byte("--play")),
	}
	if !found.acceptsVolume || !found.takesTurns {
		log.Info("voice-say is out of date; update Voice for volume control and silence during dictation",
			"path", path, "volume", found.acceptsVolume, "turns", found.takesTurns)
	}
	return found
}

func voiceSayPath() string {
	if !voiceTTSSupported {
		return ""
	}
	path, err := voiceSayLookPath(voiceSayBinary)
	if err != nil {
		return ""
	}
	return path
}
