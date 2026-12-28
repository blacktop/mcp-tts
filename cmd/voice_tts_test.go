package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blacktop/mcp-tts/internal/playback"
	"github.com/blacktop/mcp-tts/internal/speechlock"
)

func useVoiceTTSSupport(t *testing.T, supported bool) {
	t.Helper()
	original := voiceTTSSupported
	voiceTTSSupported = supported
	t.Cleanup(func() { voiceTTSSupported = original })
}

func TestRegisterVoiceTTSToolSkippedWhereUnsupported(t *testing.T) {
	originalLookPath := voiceSayLookPath
	t.Cleanup(func() { voiceSayLookPath = originalLookPath })
	voiceSayLookPath = func(string) (string, error) { return "/test/bin/voice-say", nil }
	useVoiceTTSSupport(t, false)

	_, tools := listedTools(t, true)
	assert.Equal(t, []string{"existing_tool"}, toolNames(tools),
		"voice_tts must not be offered where its playback cannot be serialized")
}

func TestRegisterVoiceTTSToolPATHGate(t *testing.T) {
	originalLookPath := voiceSayLookPath
	t.Cleanup(func() {
		voiceSayLookPath = originalLookPath
	})
	useVoiceTTSSupport(t, true)

	baselineJSON, _ := listedTools(t, false)

	voiceSayLookPath = func(string) (string, error) {
		return "", errors.New("voice-say not found")
	}
	absentJSON, absentTools := listedTools(t, true)
	assert.Equal(t, baselineJSON, absentJSON, "missing voice-say must not change tools/list")
	assert.Equal(t, []string{"existing_tool"}, toolNames(absentTools))

	voiceSayLookPath = func(name string) (string, error) {
		assert.Equal(t, voiceSayBinary, name)
		return "/test/bin/voice-say", nil
	}
	_, presentTools := listedTools(t, true)
	assert.Equal(t, []string{"existing_tool", "voice_tts"}, toolNames(presentTools))

	var voiceTool *mcp.Tool
	for _, tool := range presentTools {
		if tool.Name == "voice_tts" {
			voiceTool = tool
			break
		}
	}
	require.NotNil(t, voiceTool)
	assert.Contains(t, voiceTool.Description, "local Qwen3-TTS")
	assert.Contains(t, voiceTool.Description, "requires no API key")
	assert.Contains(t, voiceTool.Description, "several seconds")

	schemaData, err := json.Marshal(voiceTool.InputSchema)
	require.NoError(t, err)
	var schema map[string]any
	require.NoError(t, json.Unmarshal(schemaData, &schema))
	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	assert.ElementsMatch(
		t,
		[]string{"text", "voice", "tier", "style", "describe"},
		slices.Collect(maps.Keys(properties)),
	)
	voiceSchema, ok := properties["voice"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []any{"Ryan", "Aiden"}, voiceSchema["enum"])
	tierSchema, ok := properties["tier"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []any{"small", "large"}, tierSchema["enum"])
	assert.Equal(t, []any{"text"}, schema["required"])
}

// useVoiceSayHelp makes voice-say --help print help, or fail with err.
func useVoiceSayHelp(t *testing.T, help string, err error) {
	t.Helper()
	original := voiceSayHelp
	voiceSayHelp = func(context.Context, string) ([]byte, error) { return []byte(help), err }
	t.Cleanup(func() { voiceSayHelp = original })
}

func TestInspectVoiceSay(t *testing.T) {
	for _, tc := range []struct {
		name string
		help string
		err  error
		want voiceSay
	}{
		{name: "current", help: "  --play <path>\n  --volume <volume>\n", want: voiceSay{acceptsVolume: true, takesTurns: true}},
		{name: "before turns", help: "  --speed <speed>\n  --volume <volume>\n", want: voiceSay{acceptsVolume: true}},
		{name: "older release", help: "  --speed <speed>\n  --seed <seed>\n"},
		{name: "help fails", err: errors.New("exit status 64")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useVoiceSayHelp(t, tc.help, tc.err)
			tc.want.path = "/test/bin/voice-say"
			assert.Equal(t, tc.want, inspectVoiceSay(tc.want.path))
		})
	}
}

func TestVoiceTTSToolInvocation(t *testing.T) {
	originalLookPath := voiceSayLookPath
	originalRunner := voiceSayRunner
	originalSuppress := suppressSpeakingOutput
	t.Cleanup(func() {
		voiceSayLookPath = originalLookPath
		voiceSayRunner = originalRunner
		suppressSpeakingOutput = originalSuppress
	})
	lockPath := useTestSpeechLock(t)
	useVoiceTTSSupport(t, true)

	const binaryPath = "/test/bin/voice-say"
	voiceSayLookPath = func(string) (string, error) {
		return binaryPath, nil
	}
	useVoiceSayHelp(t, "  --volume <volume>       Playback volume, above 0 and at most 1.", nil)

	var (
		lockHeldWhileSpeaking bool
		gotLock               *speechlock.Lock
		gotPath               string
		gotArgs               []string
		gotText               string
	)
	voiceSayRunner = func(_ context.Context, path string, args []string, text string, lock *speechlock.Lock) error {
		lockHeldWhileSpeaking = speechLockHeld(lockPath)
		gotLock = lock
		gotPath = path
		gotArgs = slices.Clone(args)
		gotText = text
		return nil
	}
	suppressSpeakingOutput = false

	server := mcp.NewServer(
		&mcp.Implementation{Name: "voice-tts-test-server", Version: "1.0.0"},
		nil,
	)
	registerVoiceTTSTool(server)
	clientSession := connectTestClient(t, server)

	result, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "voice_tts",
		Arguments: map[string]any{
			"text":  "Local speech",
			"voice": "Ryan",
			"tier":  "small",
			"style": "calm and unhurried",
		},
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.IsError)
	assert.Equal(t, "Speaking: Local speech", extractTextFromMCPResult(result))

	assert.True(t, lockHeldWhileSpeaking, "voice-say must run under the speech lock")
	assert.NotNil(t, gotLock, "voice-say must be handed the lock to inherit")
	requireSpeechLockFree(t, lockPath)
	assert.Equal(t, binaryPath, gotPath)
	assert.Equal(t, []string{
		"--quiet",
		"--wait",
		"--voice", "Ryan",
		"--tier", "small",
		"--style", "calm and unhurried",
		"--volume", "0.5",
	}, gotArgs)
	assert.Equal(t, "Local speech", gotText)
}

func TestVoiceSayArgs(t *testing.T) {
	stringPointer := func(value string) *string {
		return &value
	}

	tests := []struct {
		name    string
		input   VoiceTTSParams
		want    []string
		wantErr string
	}{
		{
			name:  "defaults still wait quietly",
			input: VoiceTTSParams{Text: "hello"},
			want:  []string{"--quiet", "--wait"},
		},
		{
			name: "preset voice tier and style",
			input: VoiceTTSParams{
				Text:  "hello",
				Voice: stringPointer("Aiden"),
				Tier:  stringPointer("large"),
				Style: stringPointer("bright and animated"),
			},
			want: []string{
				"--quiet",
				"--wait",
				"--voice", "Aiden",
				"--tier", "large",
				"--style", "bright and animated",
			},
		},
		{
			name: "described voice",
			input: VoiceTTSParams{
				Text:     "hello",
				Describe: stringPointer("a warm documentary narrator"),
			},
			want: []string{
				"--quiet",
				"--wait",
				"--describe", "a warm documentary narrator",
			},
		},
		{
			name: "voice conflicts with describe",
			input: VoiceTTSParams{
				Text:     "hello",
				Voice:    stringPointer("Ryan"),
				Describe: stringPointer("a warm narrator"),
			},
			wantErr: "voice and describe cannot be used together",
		},
		{
			name: "invalid voice",
			input: VoiceTTSParams{
				Text:  "hello",
				Voice: stringPointer("Unknown"),
			},
			wantErr: `unsupported voice "Unknown"; expected Ryan or Aiden`,
		},
		{
			name: "invalid tier",
			input: VoiceTTSParams{
				Text: "hello",
				Tier: stringPointer("medium"),
			},
			wantErr: `unsupported tier "medium"; expected small or large`,
		},
		{
			name:    "empty text",
			input:   VoiceTTSParams{},
			wantErr: "empty text provided",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := voiceSayArgs(test.input)
			if test.wantErr != "" {
				require.EqualError(t, err, test.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestCallVoiceTTSCommandFailure(t *testing.T) {
	originalRunner := voiceSayRunner
	t.Cleanup(func() { voiceSayRunner = originalRunner })
	lockPath := useTestSpeechLock(t)
	voiceSayRunner = func(context.Context, string, []string, string, *speechlock.Lock) error {
		return errors.New("model failed to load")
	}

	result := callVoiceTTS(context.Background(), voiceSay{path: "/test/bin/voice-say"}, VoiceTTSParams{Text: "hello"})
	require.NotNil(t, result)
	assert.True(t, result.IsError)
	assert.Contains(t, extractTextFromMCPResult(result), "voice-say failed: model failed to load")
	requireSpeechLockFree(t, lockPath)
}

func TestCallVoiceTTSReportsBusySpeechLock(t *testing.T) {
	originalRunner := voiceSayRunner
	t.Cleanup(func() { voiceSayRunner = originalRunner })
	lockPath := useTestSpeechLock(t)
	useAdmissionTimeout(t, 150*time.Millisecond)
	holdSpeechLock(t, lockPath, "openai_tts")
	runnerCalled := false
	voiceSayRunner = func(context.Context, string, []string, string, *speechlock.Lock) error {
		runnerCalled = true
		return nil
	}

	result := callVoiceTTS(context.Background(), voiceSay{path: "/test/bin/voice-say"}, VoiceTTSParams{Text: "hello"})
	require.NotNil(t, result)
	assert.True(t, result.IsError)
	assert.Contains(t, extractTextFromMCPResult(result), "speech is busy")
	assert.False(t, runnerCalled, "voice-say must not start while other speech holds the lock")
}

func TestCallVoiceTTSRejectsNoPlay(t *testing.T) {
	originalRunner := voiceSayRunner
	originalOutputDir := outputDir
	originalNoPlay := noPlay
	t.Cleanup(func() {
		voiceSayRunner = originalRunner
		outputDir = originalOutputDir
		noPlay = originalNoPlay
	})
	lockPath := useTestSpeechLock(t)

	runnerCalled := false
	voiceSayRunner = func(context.Context, string, []string, string, *speechlock.Lock) error {
		runnerCalled = true
		return nil
	}
	outputDir = t.TempDir()
	noPlay = true

	result := callVoiceTTS(context.Background(), voiceSay{path: "/test/bin/voice-say"}, VoiceTTSParams{Text: "hello"})
	require.NotNil(t, result)
	assert.True(t, result.IsError)
	assert.Contains(t, extractTextFromMCPResult(result), "voice_tts cannot run with --no-play")
	_, statErr := os.Stat(lockPath)
	assert.True(t, os.IsNotExist(statErr), "a rejected call must not touch the speech lock")
	assert.False(t, runnerCalled)
}

func listedTools(t *testing.T, registerVoice bool) ([]byte, []*mcp.Tool) {
	t.Helper()

	server := mcp.NewServer(
		&mcp.Implementation{Name: "voice-tts-list-test-server", Version: "1.0.0"},
		nil,
	)
	mcp.AddTool(server, &mcp.Tool{Name: "existing_tool"}, func(
		context.Context,
		*mcp.CallToolRequest,
		struct{},
	) (*mcp.CallToolResult, any, error) {
		return textResult("existing"), nil, nil
	})
	if registerVoice {
		registerVoiceTTSTool(server)
	}

	clientSession := connectTestClient(t, server)
	result, err := clientSession.ListTools(context.Background(), nil)
	require.NoError(t, err)

	data, err := json.Marshal(result)
	require.NoError(t, err)
	return data, result.Tools
}

func connectTestClient(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(context.Background(), serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = serverSession.Close()
	})

	client := mcp.NewClient(
		&mcp.Implementation{Name: "voice-tts-test-client", Version: "1.0.0"},
		nil,
	)
	clientSession, err := client.Connect(context.Background(), clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = clientSession.Close()
	})
	return clientSession
}

func toolNames(tools []*mcp.Tool) []string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	return names
}

// turnTaker is a voice-say that waits for its own turn.
var turnTaker = voiceSay{path: "/test/bin/voice-say", acceptsVolume: true, takesTurns: true}

func useTurnPlayer(t *testing.T) string {
	t.Helper()
	skipWithoutVoiceSay(t)
	fakeSessionMode(t, sessionAqua, "Aqua")
	original := turnPlayer
	turnPlayer = func() string { return turnTaker.path }
	t.Cleanup(func() { turnPlayer = original })
	return useTestSpeechLock(t)
}

func useShortVoiceAnswerWait(t *testing.T) {
	t.Helper()
	original := voiceAnswerWait
	voiceAnswerWait = 50 * time.Millisecond
	t.Cleanup(func() { voiceAnswerWait = original })
}

func TestVoiceTTSInTurnSharesSpeechLock(t *testing.T) {
	path := useTurnPlayer(t)
	useTestServer(t)
	players := useStandInPlayers(t, []string{"ok"})
	input := VoiceTTSParams{Text: "hello"}

	t.Run("lock timeout wins over pending reply", func(t *testing.T) {
		useShortVoiceAnswerWait(t)
		useAdmissionTimeout(t, voiceAnswerWait)
		holdSpeechLock(t, path, "openai_tts")
		busy := callVoiceTTS(t.Context(), turnTaker, input)
		message := extractTextFromMCPResult(busy)
		require.True(t, busy.IsError, message)
		require.Contains(t, message, "speech is busy")
		require.Contains(t, message, "recorded holder: openai_tts")
		require.Empty(t, players.started())
	})

	result := callVoiceTTS(t.Context(), turnTaker, input)
	assert.False(t, result.IsError)
	require.Len(t, players.started(), 1)
	spec := players.started()[0]
	assert.NotNil(t, spec.Lock)
	assert.True(t, spec.SelfTimed, "waiting must not use up the time for speaking")
	requireSpeechLockFree(t, path)
}

func TestVoiceTTSInTurnReportsFailure(t *testing.T) {
	useTurnPlayer(t)
	useTestServer(t)
	useStandInPlayers(t, []string{"echo-stdin"})

	result := callVoiceTTS(context.Background(), turnTaker, VoiceTTSParams{Text: "hello"})
	assert.True(t, result.IsError)
	assert.Contains(t, extractTextFromMCPResult(result), "heard: hello")
}

func TestVoiceTTSAnswersWhileALongDictationHoldsIt(t *testing.T) {
	path := useTurnPlayer(t)
	useTestServer(t)
	useShortVoiceAnswerWait(t)
	original := suppressSpeakingOutput
	suppressSpeakingOutput = true
	t.Cleanup(func() { suppressSpeakingOutput = original })
	useStandInPlayers(t, []string{"hang"})
	start := startPlayback
	started := make(chan *playback.Proc, 1)
	startPlayback = func(spec playback.Spec) (*playback.Proc, error) {
		proc, err := start(spec)
		started <- proc
		return proc, err
	}

	request, cancel := context.WithCancel(context.Background())
	result := callVoiceTTS(request, turnTaker, VoiceTTSParams{Text: "hello"})
	cancel()
	require.False(t, result.IsError)
	require.Equal(t, "Speech pending", extractTextFromMCPResult(result))
	select {
	case proc := <-started:
		require.NotNil(t, proc)
		assert.True(t, speechLockHeld(path), "answering must not unlock a running player")
		select {
		case <-proc.Done():
			t.Fatal("cancelling an answered request stopped its child")
		case <-time.After(150 * time.Millisecond):
		}
	case <-time.After(5 * time.Second):
		t.Fatal("voice-say never started")
	}
}

func TestCancellingVoiceTTSInTurnStopsIt(t *testing.T) {
	useTurnPlayer(t)
	useTestServer(t)
	useStandInPlayers(t, []string{"hang"})

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	started := time.Now()
	result := callVoiceTTS(ctx, turnTaker, VoiceTTSParams{Text: "hello"})
	assert.Equal(t, "Request cancelled", extractTextFromMCPResult(result))
	assert.Less(t, time.Since(started), 10*time.Second)
}

func TestConcurrentVoiceUsesModelBudget(t *testing.T) {
	skipWithoutVoiceSay(t)
	useTestSpeechLock(t)
	sequentialTTS = false
	players := useStandInPlayers(t, []string{"ok"})
	input := VoiceTTSParams{Text: "hello"}
	result := callVoiceTTS(t.Context(), turnTaker, input)
	require.False(t, result.IsError)
	require.Len(t, players.started(), 1)
	spec := players.started()[0]
	assert.False(t, spec.SelfTimed)
	assert.Equal(t, playback.BudgetForVoice(len(input.Text)), spec.Budget)
	assert.Nil(t, spec.Lock)
}
