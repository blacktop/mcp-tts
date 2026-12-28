//go:build darwin

package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/charmbracelet/log"

	"github.com/blacktop/mcp-tts/internal/playback"
	"github.com/blacktop/mcp-tts/internal/speechlock"
)

// afplayStartupWindow is how long a clip's start waits to catch afplay failing
// at once (unreadable file, no output device). afplay has no readiness signal,
// so this is an early-failure heuristic and not proof that audio is audible.
const afplayStartupWindow = 250 * time.Millisecond

// afplayArgs returns the afplay arguments that play path at the configured
// volume.
func afplayArgs(path string) []string {
	return []string{"-v", volumeArg(), path}
}

// openClip returns data as an open file without a name. A player given it keeps
// it even if this server exits before the player has read it.
func openClip(data []byte) (*os.File, error) {
	f, err := os.CreateTemp("", "mcp-tts-audio-*")
	if err != nil {
		return nil, err
	}
	_, err = f.Write(data)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err = errors.Join(err, os.Remove(f.Name())); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// startClip uses the same speech lock for Voice and afplay across sessions.
func startClip(ctx context.Context, c clip) error {
	player := turnPlayer()
	if player == "" || !useVoiceTurns() {
		_, err := launchClip(ctx, "", c)
		return err
	}
	if !voiceTurns.next.TryLock() {
		return errTurnBusy
	}
	admission, cancel := context.WithTimeout(ctx, admissionTimeout)
	defer cancel()
	_, err := voiceTurns.startReserved(admission, func() (*playback.Proc, error) {
		// The turn belongs to whichever player actually starts, including afplay.
		return launchClip(admission, player, c)
	})
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		path, err := speechLockPath()
		if err != nil {
			return fmt.Errorf("speech lock unavailable: %w", err)
		}
		return speechBusyError(speechlock.ReadHolder(path))
	}
	return err
}

func launchClip(ctx context.Context, player string, c clip) (*playback.Proc, error) {
	if c.format == clipPCM {
		var wav bytes.Buffer
		if err := writeWAVHeader(&wav, len(c.data), c.sampleRate, 1, 16); err != nil {
			return nil, fmt.Errorf("building WAV for %s: %w", c.label, err)
		}
		wav.Write(c.data)
		c.format, c.data = "wav", wav.Bytes()
	}
	lock, err := acquireSpeechLock(ctx, c.label)
	if err != nil {
		return nil, err
	}
	proc, err := startClipPlayer(ctx, player, c, lock)
	if err != nil {
		lock.Release()
	}
	return proc, err
}

// Keep the same lock through fallback. A successful start transfers the
// supervisor's descriptor to detachPlayback.
func startClipPlayer(
	ctx context.Context, player string, c clip, lock *speechlock.Lock,
) (*playback.Proc, error) {
	if player != "" {
		proc, err := startClipInTurn(player, c, lock)
		switch {
		case err == nil:
			log.Info("Speaking text when its turn comes", "label", c.label)
			detachPlayback(c.label, proc, lock.Release)
			return proc, nil
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case serverCtx.Err() != nil:
			return nil, serverCtx.Err()
		}
		log.Warn("voice-say cannot play the clip; using afplay", "label", c.label, "error", err)
	}
	return startAfplay(c, lock)
}

func startAfplay(c clip, lock *speechlock.Lock) (*playback.Proc, error) {
	path, removeFile, err := writeTempFile("mcp-tts-audio-*."+c.format, c.data)
	if err != nil {
		return nil, fmt.Errorf("preparing audio for %s: %w", c.label, err)
	}
	proc, err := startPlayback(playback.Spec{
		Label:         c.label,
		Path:          afplayBinPath,
		Args:          afplayArgs(path),
		Budget:        c.budget,
		Lock:          lock,
		StartupWindow: afplayStartupWindow,
		Diagnose:      playbackDiagnostic(),
	})
	if err != nil {
		removeFile()
		return nil, fmt.Errorf("failed to start playback: %w", err)
	}
	log.Info("Speaking text", "label", c.label)
	detachPlayback(c.label, proc, func() {
		lock.Release()
		removeFile()
	})
	return proc, nil
}

// startClipInTurn plays a clip with a voice-say that waits for its own turn.
// voice-say bounds the playback itself; waiting for a dictation, or starting
// over after one, must not use up the clip's budget.
func startClipInTurn(player string, c clip, lock *speechlock.Lock) (*playback.Proc, error) {
	audio, err := openClip(c.data)
	if err != nil {
		return nil, fmt.Errorf("preparing audio for %s: %w", c.label, err)
	}
	defer func() {
		if err := audio.Close(); err != nil {
			log.Warn("Closing Voice audio failed", "label", c.label, "error", err)
		}
	}()
	return startPlayback(playback.Spec{
		Label:         c.label,
		Path:          player,
		Args:          []string{"--quiet", "--wait", "--volume", volumeArg(), "--play", "-"},
		Stdin:         audio,
		Lock:          lock,
		SelfTimed:     true,
		StartupWindow: afplayStartupWindow,
	})
}

// playbackDiagnostic returns the diagnostic run when a player overruns its
// budget: a short stack sample of the player, saved for later inspection.
func playbackDiagnostic() func(context.Context, playback.Incident) {
	return func(ctx context.Context, incident playback.Incident) {
		dir, err := playback.DefaultIncidentDir()
		if err != nil {
			log.Warn("Playback incident not recorded", "error", err)
			return
		}
		path, err := playback.CaptureIncident(ctx, dir, incident)
		if err != nil {
			log.Warn("Playback incident report is incomplete", "path", path, "error", err)
			return
		}
		log.Warn("Playback incident recorded", "path", path)
	}
}
