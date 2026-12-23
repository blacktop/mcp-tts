package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

// runMainEnv makes the test binary behave as the mcp-tts binary, for tests that
// need the server in a process of its own.
const runMainEnv = "MCP_TTS_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) != "" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// voiceSayStandIn is a silent voice-say that would speak for a minute. It
// records its start and whether it was asked to stop.
const voiceSayStandIn = `#!/bin/sh
case "$*" in *--help*) exit 0 ;; esac
trap 'echo stopped >>"$VOICE_LOG"; exit 143' TERM
sleep 60 >/dev/null 2>&1 &
echo started >>"$VOICE_LOG"
wait $!
`

// Claude Code interrupts the server, Codex terminates it, and closing the terminal
// hangs it up. voice_tts speaks only for as long as its request lives, so voice-say
// must not outlive any of them.
func TestSignalStopsVoiceTTS(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("voice_tts is not available on this platform")
	}
	binary, err := os.Executable()
	require.NoError(t, err)
	binDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "voice-say"), []byte(voiceSayStandIn), 0o700))

	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			home := t.TempDir()
			voiceLog := filepath.Join(home, "voice.log")
			readLog := func() string {
				data, _ := os.ReadFile(voiceLog) // missing until voice-say starts
				return string(data)
			}
			server := exec.Command(binary)
			server.Env = append(os.Environ(), runMainEnv+"=1", "PATH="+binDir+":/usr/bin:/bin",
				"HOME="+home, "XDG_CACHE_HOME="+home, "VOICE_LOG="+voiceLog)

			client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "signal-test", Version: "1.0.0"}, nil)
			session, err := client.Connect(t.Context(), &sdkmcp.CommandTransport{Command: server}, nil)
			require.NoError(t, err)
			t.Cleanup(func() { _ = server.Process.Kill() })
			go func() {
				_, _ = session.CallTool(t.Context(), &sdkmcp.CallToolParams{
					Name: "voice_tts", Arguments: map[string]any{"text": "hello"},
				})
			}()
			require.Eventually(t, func() bool { return strings.Contains(readLog(), "started") },
				20*time.Second, 20*time.Millisecond, "voice-say never started")

			require.NoError(t, server.Process.Signal(sig))
			require.NoError(t, session.Wait(), "a signal is the normal end of a session")
			require.Contains(t, readLog(), "stopped", "voice-say outlived the server")
		})
	}
}
