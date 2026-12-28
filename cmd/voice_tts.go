/*
Copyright © 2026 blacktop

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
*/
package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/log"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/blacktop/mcp-tts/internal/playback"
	"github.com/blacktop/mcp-tts/internal/speechlock"
)

var (
	voiceSayRunner = runVoiceSayCommand
	// voiceAnswerWait is how long a voice_tts call waits for speech that takes
	// turns. Such speech may first wait for a dictation of any length, and
	// Codex gives up on a tool after 60 seconds. A variable so tests can
	// shorten it.
	voiceAnswerWait = 45 * time.Second
	// voiceTTSSupported is false on Windows. voice-say runs MLX models and
	// exists only for macOS, and on Windows speech is serialized by the hidden
	// player, which a voice-say child would bypass.
	voiceTTSSupported = runtime.GOOS != "windows"
)

type VoiceTTSParams struct {
	Text     string  `json:"text" mcp:"The text to speak aloud locally with Voice"`
	Voice    *string `json:"voice,omitempty,omitzero" mcp:"Preset voice: Ryan or Aiden"`
	Tier     *string `json:"tier,omitempty,omitzero" mcp:"Model tier: small or large"`
	Style    *string `json:"style,omitempty,omitzero" mcp:"Free-text delivery style"`
	Describe *string `json:"describe,omitempty,omitzero" mcp:"Free-text voice description; conflicts with voice and forces the 1.7B model"`
}

func buildVoiceTTSSchema() json.RawMessage {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"text": map[string]any{
				"type":        "string",
				"description": "The text to speak aloud locally with Voice",
			},
			"voice": map[string]any{
				"type":        "string",
				"description": "Preset voice. Conflicts with describe.",
				"enum":        []string{"Ryan", "Aiden"},
			},
			"tier": map[string]any{
				"type":        "string",
				"description": "Model tier. small is faster; large is higher quality.",
				"enum":        []string{"small", "large"},
			},
			"style": map[string]any{
				"type":        "string",
				"description": "Free-text delivery style, for example \"calm and unhurried\".",
			},
			"describe": map[string]any{
				"type":        "string",
				"description": "Create a voice from a description. Conflicts with voice and always uses the 1.7B VoiceDesign model.",
			},
		},
		"required": []string{"text"},
	}
	data, err := json.Marshal(schema)
	if err != nil {
		panic(fmt.Sprintf("failed to marshal voice_tts schema: %v", err))
	}
	return data
}

func registerVoiceTTSTool(server *mcp.Server) {
	binaryPath := voiceSayPath()
	if binaryPath == "" {
		return
	}

	tool := &mcp.Tool{
		Name:  "voice_tts",
		Title: "Voice Local TTS",
		Description: "Speaks with local Qwen3-TTS models through MLX and requires no API key. " +
			"Prefer it over say_tts. Model startup takes several seconds. " +
			"Playback is direct; server audio-file saving is unavailable.",
		InputSchema: buildVoiceTTSSchema(),
		Annotations: speechAnnotations("Voice Local Text-to-Speech", false),
	}

	// Checked on first use rather than at startup, since voice_tts may never run.
	installed := sync.OnceValue(func() voiceSay { return inspectVoiceSay(binaryPath) })
	mcp.AddTool(server, tool, func(
		ctx context.Context,
		_ *mcp.CallToolRequest,
		input VoiceTTSParams,
	) (*mcp.CallToolResult, any, error) {
		return callVoiceTTS(ctx, installed(), input), nil, nil
	})
}

func callVoiceTTS(ctx context.Context, player voiceSay, input VoiceTTSParams) *mcp.CallToolResult {
	if ctx.Err() != nil {
		return textResult("Request cancelled")
	}

	args, err := voiceSayArgs(input)
	if err != nil {
		return errorResult(fmt.Sprintf("Error: %v", err))
	}
	if player.acceptsVolume {
		args = append(args, "--volume", volumeArg())
	}
	if !shouldPlay() {
		return errorResult("Error: voice_tts cannot run with --no-play because voice-say does not expose audio-file output")
	}

	log.Debug("Voice TTS tool called", "path", player.path, "args", args)
	if player.takesTurns && useVoiceTurns() {
		return speakInTurn(ctx, player.path, args, input.Text)
	}
	lock, err := acquireSpeechLock(ctx, "voice_tts")
	if err != nil {
		return voiceFailure(ctx, err.Error())
	}
	defer lock.Release()
	stopSpeaking := beginRexSpeaking(ctx)
	defer stopSpeaking()

	return voiceResult(ctx, input.Text, voiceSayRunner(ctx, player.path, args, input.Text, lock))
}

func voiceFailure(ctx context.Context, message string) *mcp.CallToolResult {
	if ctx.Err() != nil {
		return textResult("Request cancelled")
	}
	return errorResult("Error: " + message)
}

// A request queued behind a local player can answer while it waits. Otherwise
// resolve cross-server contention before the reply timer can report success.
func reserveVoiceSpeech(ctx context.Context) (*speechlock.Lock, error) {
	if !voiceTurns.next.TryLock() {
		return nil, errTurnBusy
	}
	if voiceTurns.previous != nil {
		select {
		case <-voiceTurns.previous:
		default:
			return nil, nil
		}
	}
	lock, err := acquireSpeechLock(ctx, "voice_tts")
	if err != nil {
		voiceTurns.next.Unlock()
	}
	return lock, err
}

// Once the call answers, the supervisor continues independently of ctx.
func speakInTurn(ctx context.Context, path string, args []string, text string) *mcp.CallToolResult {
	answerAt := time.Now().Add(voiceAnswerWait)
	lock, err := reserveVoiceSpeech(ctx)
	if err != nil {
		return voiceFailure(ctx, err.Error())
	}
	speech, stop := context.WithCancel(serverCtx)
	ended := make(chan error, 1)
	playbackWG.Go(func() {
		defer stop()
		err := runVoiceTurn(speech, path, args, text, lock)
		if err != nil && speech.Err() == nil {
			log.Warn("voice-say failed", "error", err)
		}
		ended <- err
	})
	timer := time.NewTimer(time.Until(answerAt))
	defer timer.Stop()
	select {
	case err := <-ended:
		return voiceResult(ctx, text, err)
	case <-ctx.Done():
		stop()
		if err := <-ended; err != nil {
			log.Debug("voice-say ended during cancellation", "error", err)
		}
		return textResult("Request cancelled")
	case <-timer.C:
		return pendingVoiceResult(text)
	}
}

func pendingVoiceResult(text string) *mcp.CallToolResult {
	if suppressSpeakingOutput {
		return textResult("Speech pending")
	}
	return textResult("Speaking: " + text + " (still waiting for its turn or being spoken)")
}

func runVoiceTurn(
	ctx context.Context, path string, args []string, text string, lock *speechlock.Lock,
) error {
	proc, err := voiceTurns.startReserved(ctx, func() (*playback.Proc, error) {
		if lock == nil {
			var err error
			lock, err = acquireSpeechLock(ctx, "voice_tts")
			if err != nil {
				return nil, err
			}
		}
		return startPlayback(playback.Spec{
			Label:     "voice_tts",
			Path:      path,
			Args:      args,
			Stdin:     strings.NewReader(text),
			Lock:      lock,
			SelfTimed: true,
		})
	})
	defer lock.Release()
	if err != nil {
		return err
	}
	stopSpeaking := beginRexSpeaking(ctx)
	defer stopSpeaking()
	return proc.Wait(ctx)
}

func voiceResult(ctx context.Context, text string, err error) *mcp.CallToolResult {
	if err != nil {
		return voiceFailure(ctx, "voice-say failed: "+err.Error())
	}
	return textResult(formatSaveResult(text, "", true))
}

func voiceSayArgs(input VoiceTTSParams) ([]string, error) {
	if input.Text == "" {
		return nil, fmt.Errorf("empty text provided")
	}
	if input.Voice != nil && input.Describe != nil {
		return nil, fmt.Errorf("voice and describe cannot be used together")
	}

	args := []string{"--quiet", "--wait"}
	if input.Voice != nil {
		switch *input.Voice {
		case "Ryan", "Aiden":
			args = append(args, "--voice", *input.Voice)
		default:
			return nil, fmt.Errorf("unsupported voice %q; expected Ryan or Aiden", *input.Voice)
		}
	}
	if input.Tier != nil {
		switch *input.Tier {
		case "small", "large":
			args = append(args, "--tier", *input.Tier)
		default:
			return nil, fmt.Errorf("unsupported tier %q; expected small or large", *input.Tier)
		}
	}
	if input.Style != nil {
		args = append(args, "--style", *input.Style)
	}
	if input.Describe != nil {
		args = append(args, "--describe", *input.Describe)
	}
	return args, nil
}

// runVoiceSayCommand runs voice-say under the normal model startup and
// playback budget, including when concurrent speech disables the lock.
func runVoiceSayCommand(
	ctx context.Context, binaryPath string, args []string, text string, lock *speechlock.Lock,
) error {
	proc, err := startPlayback(playback.Spec{
		Label:    "voice_tts",
		Path:     binaryPath,
		Args:     args,
		Stdin:    strings.NewReader(text),
		Budget:   playback.BudgetForVoice(len(text)),
		Lock:     lock,
		Diagnose: playbackDiagnostic(),
	})
	if err != nil {
		return err
	}
	return proc.Wait(ctx)
}
