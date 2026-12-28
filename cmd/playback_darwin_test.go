//go:build darwin

package cmd

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blacktop/mcp-tts/internal/playback"
)

func testClip(format string) clip {
	return clip{label: "openai_tts", format: format, data: []byte("audio bytes"), sampleRate: 24000, budget: 10 * time.Second}
}

func TestStartClipPlaysUnderLockAndCleansUp(t *testing.T) {
	path := useTestSpeechLock(t)
	useTestServer(t)
	players := useStandInPlayers(t, []string{"sleep", "600ms"})

	require.NoError(t, startClip(context.Background(), testClip(clipMP3)))
	started := players.started()
	require.Len(t, started, 1)
	spec := started[0]
	assert.Equal(t, afplayBinPath, spec.Path)
	assert.Equal(t, 10*time.Second, spec.Budget)
	assert.Equal(t, afplayStartupWindow, spec.StartupWindow)
	assert.NotNil(t, spec.Lock, "afplay must inherit the speech lock")
	assert.NotNil(t, spec.Diagnose, "an overrunning player must be sampled")

	require.Len(t, spec.Args, 3)
	assert.Equal(t, []string{"-v", "0.5"}, spec.Args[:2], "afplay must play at the configured volume")
	audioPath := spec.Args[2]
	assert.Equal(t, ".mp3", filepath.Ext(audioPath))
	data, err := os.ReadFile(audioPath)
	require.NoError(t, err)
	assert.Equal(t, "audio bytes", string(data))
	assert.True(t, speechLockHeld(path), "lock must stay held while afplay is still playing")

	playbackWG.Wait()
	requireSpeechLockFree(t, path)
	_, err = os.Stat(audioPath)
	assert.True(t, os.IsNotExist(err), "temp audio file must be removed after playback")
}

func TestPlayAIFFPlaysThroughAfplayAtVolume(t *testing.T) {
	path := useTestSpeechLock(t)
	useTestServer(t)
	fakeSessionMode(t, sessionAqua, "Aqua")
	players := useStandInPlayers(t, []string{"sleep", "300ms"})

	require.NoError(t, playAIFF(context.Background(), "hello", []byte("aiff bytes")))
	started := players.started()
	require.Len(t, started, 1)
	spec := started[0]
	require.Len(t, spec.Args, 3)
	audioPath := spec.Args[2]
	assert.Equal(t, afplayBinPath, spec.Path)
	assert.Equal(t, []string{"-v", "0.5", audioPath}, spec.Args)
	assert.Equal(t, ".aiff", filepath.Ext(audioPath))
	assert.Equal(t, playback.BudgetForText(len("hello")), spec.Budget)
	assert.NotNil(t, spec.Lock, "afplay must hold the speech lock")
	data, err := os.ReadFile(audioPath)
	require.NoError(t, err)
	assert.Equal(t, "aiff bytes", string(data))
	playbackWG.Wait()
	requireSpeechLockFree(t, path)
}

func TestStartClipWrapsPCMInWAV(t *testing.T) {
	useTestSpeechLock(t)
	useTestServer(t)
	players := useStandInPlayers(t, []string{"sleep", "300ms"})

	require.NoError(t, startClip(context.Background(), testClip(clipPCM)))
	args := players.started()[0].Args
	audioPath := args[len(args)-1]
	assert.Equal(t, ".wav", filepath.Ext(audioPath))
	data, err := os.ReadFile(audioPath)
	require.NoError(t, err)
	assert.Equal(t, "RIFF", string(data[:4]), "afplay cannot play headerless PCM")
	assert.Equal(t, "audio bytes", string(data[len(data)-len("audio bytes"):]))
}

func TestStartClipSurfacesImmediatePlayerFailure(t *testing.T) {
	path := useTestSpeechLock(t)
	useTestServer(t)
	players := useStandInPlayers(t, []string{"fail", "AudioFileOpen failed"})

	err := startClip(context.Background(), testClip(clipMP3))
	require.ErrorContains(t, err, "failed to start playback")
	require.ErrorContains(t, err, "AudioFileOpen failed")
	requireSpeechLockFree(t, path)
	args := players.started()[0].Args
	_, statErr := os.Stat(args[len(args)-1])
	assert.True(t, os.IsNotExist(statErr), "temp audio file must be removed after a failed start")
}

func TestStartClipLeavesLateFailureToTheLog(t *testing.T) {
	path := useTestSpeechLock(t)
	useTestServer(t)
	// Longer than the startup window: the tool call has already succeeded.
	useStandInPlayers(t, []string{"sleep", (afplayStartupWindow + 300*time.Millisecond).String()})

	began := time.Now()
	require.NoError(t, startClip(context.Background(), testClip(clipMP3)))
	assert.GreaterOrEqual(t, time.Since(began), afplayStartupWindow, "start must wait out the startup window")
	playbackWG.Wait()
	requireSpeechLockFree(t, path)
}

func TestStartClipReportsBusyWithoutPlaying(t *testing.T) {
	path := useTestSpeechLock(t)
	useTestServer(t)
	useAdmissionTimeout(t, 150*time.Millisecond)
	holdSpeechLock(t, path, "say_tts")
	players := useStandInPlayers(t, []string{"ok"})

	err := startClip(context.Background(), testClip(clipMP3))
	require.ErrorContains(t, err, "speech is busy")
	require.ErrorContains(t, err, "recorded holder: say_tts")
	assert.Empty(t, players.started())
	leftovers, _ := filepath.Glob(filepath.Join(os.TempDir(), "mcp-tts-audio-*"))
	for _, leftover := range leftovers {
		info, statErr := os.Stat(leftover)
		if statErr == nil && time.Since(info.ModTime()) < 5*time.Second {
			t.Fatalf("temp audio file %s left behind after a busy admission", leftover)
		}
	}
}

func TestStartClipCancelledDuringAdmission(t *testing.T) {
	path := useTestSpeechLock(t)
	useTestServer(t)
	holdSpeechLock(t, path, "say_tts")
	players := useStandInPlayers(t, []string{"ok"})

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	err := startClip(ctx, testClip(clipMP3))
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, players.started())
}

func TestPlayMP3RejectsCorruptAudioBeforePlaying(t *testing.T) {
	useTestSpeechLock(t)
	useTestServer(t)
	fakeSessionMode(t, sessionAqua, "Aqua")
	players := useStandInPlayers(t, []string{"ok"})

	err := playMP3(context.Background(), "openai_tts", "hello", []byte("not an mp3"))
	require.ErrorContains(t, err, "failed to decode audio")
	assert.Empty(t, players.started(), "a corrupt response must not reach the player")
}

func TestPlayMP3BudgetsFromMeasuredDuration(t *testing.T) {
	useTestSpeechLock(t)
	useTestServer(t)
	fakeSessionMode(t, sessionAqua, "Aqua")
	players := useStandInPlayers(t, []string{"ok"})
	data, err := os.ReadFile(filepath.Join("testdata", "tone-3s.mp3"))
	require.NoError(t, err)

	require.NoError(t, playMP3(context.Background(), "openai_tts", "hello", data))
	playbackWG.Wait()
	budget := players.started()[0].Budget
	assert.InDelta(t, playback.BudgetForDuration(3*time.Second).Seconds(), budget.Seconds(), 1.0,
		"budget must come from the clip's real length")
}

func TestPlayPCMBudgetsFromSampleCount(t *testing.T) {
	useTestSpeechLock(t)
	useTestServer(t)
	fakeSessionMode(t, sessionAqua, "Aqua")
	players := useStandInPlayers(t, []string{"ok"})

	fourSeconds := make([]byte, 4*24000*2)
	require.NoError(t, playPCM(context.Background(), "google_tts", "hello", fourSeconds, 24000))
	playbackWG.Wait()
	assert.Equal(t, playback.BudgetForDuration(4*time.Second), players.started()[0].Budget)
}

func TestVoiceTurnWaitsForFallbackAfplay(t *testing.T) {
	path := useTurnPlayer(t)
	players := useStandInPlayers(t, []string{"echo-stdin"}, []string{"hang"}, []string{"ok"})
	stop := useTestServer(t)

	require.NoError(t, startClip(t.Context(), testClip(clipPCM)))
	started := players.started()
	require.Len(t, started, 2)
	assert.Equal(t, turnTaker.path, started[0].Path)
	require.Equal(t, afplayBinPath, started[1].Path)
	assert.NotNil(t, started[1].Lock, "afplay takes no turns, so it needs the lock")

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	result := callVoiceTTS(ctx, turnTaker, VoiceTTSParams{Text: "next"})
	assert.Equal(t, "Request cancelled", extractTextFromMCPResult(result))
	assert.Len(t, players.started(), 2, "Voice must wait until fallback playback exits")

	stopPlayback(stop)
	requireSpeechLockFree(t, path)
}

func TestVoiceReceivesTheClip(t *testing.T) {
	useStandInPlayers(t, []string{"echo-stdin"})

	_, err := startClipInTurn(turnTaker.path, testClip(clipMP3), nil)
	require.ErrorContains(t, err, "heard: audio bytes")
}

func TestStartClipTakesATurnWithVoice(t *testing.T) {
	path := useTurnPlayer(t)
	useAdmissionTimeout(t, 100*time.Millisecond)
	players := useStandInPlayers(t, []string{"hang"}, []string{"ok"})
	cancel := useTestServer(t)
	other := holdSpeechLock(t, path, "say_tts")
	err := startClip(t.Context(), testClip(clipMP3))
	require.ErrorContains(t, err, "recorded holder: say_tts")
	require.ErrorContains(t, err, "speech is busy")
	require.Empty(t, players.started(), "contention must not start Voice or afplay")
	other.Release()

	require.NoError(t, startClip(t.Context(), testClip(clipMP3)))
	require.Len(t, players.started(), 1)
	spec := players.started()[0]
	assert.Equal(t, "/test/bin/voice-say", spec.Path)
	assert.Equal(t, []string{"--quiet", "--wait", "--volume", volumeArg(), "--play", "-"}, spec.Args)
	assert.NotNil(t, spec.Lock)
	assert.True(t, speechLockHeld(path), "other servers must wait for Voice")
	assert.True(t, spec.SelfTimed)
	// A server that exits must not take the clip away before it is read.
	audio, ok := spec.Stdin.(*os.File)
	require.True(t, ok, "anything but a file is copied by the server while it lives")
	_, err = os.Stat(audio.Name())
	assert.True(t, os.IsNotExist(err), "nobody is left to delete a named file")

	// Concurrent speech was asked for, so it must not wait for a turn.
	sequentialTTS = false
	require.NoError(t, startClip(context.Background(), testClip(clipMP3)))
	assert.Equal(t, afplayBinPath, players.started()[1].Path)
	stopPlayback(cancel)
	requireSpeechLockFree(t, path)
}

func TestBackgroundVoiceWaitsForDetachedGUIClip(t *testing.T) {
	fakeSessionMode(t, sessionRoutable, "Background")
	fakeGUIJobs(t, nil, nil, nil)
	useTestSpeechLock(t)
	useAdmissionTimeout(t, 100*time.Millisecond)
	useTestServer(t)
	players := useStandInPlayers(t, []string{"ok"})
	finished := make(chan struct{})
	waitGUIJobFn = func(ctx context.Context, _ guiJobHandle) error {
		select {
		case <-finished:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	ctx := t.Context()
	require.NoError(t, playAIFF(ctx, "hello", []byte("aiff bytes")))
	input := VoiceTTSParams{Text: "next"}
	result := callVoiceTTS(ctx, turnTaker, input)
	assert.True(t, result.IsError)
	assert.Contains(t, extractTextFromMCPResult(result), "speech is busy")
	assert.Empty(t, players.started())

	close(finished)
	playbackWG.Wait()
	require.False(t, callVoiceTTS(ctx, turnTaker, input).IsError)
	require.Len(t, players.started(), 1)
	assert.NotNil(t, players.started()[0].Lock)
}

func TestTurnAdmissionBeforeStartingAnotherPlayer(t *testing.T) {
	useTestServer(t)
	useTurnPlayer(t)
	players := useStandInPlayers(t, []string{"hang"}, []string{"ok"})
	require.NoError(t, startClip(t.Context(), testClip(clipMP3)))

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err := startClip(ctx, testClip(clipPCM))
	require.ErrorIs(t, err, context.DeadlineExceeded)
	ctx, cancelVoice := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancelVoice()
	result := callVoiceTTS(ctx, turnTaker, VoiceTTSParams{Text: "next"})
	assert.Equal(t, "Request cancelled", extractTextFromMCPResult(result))
	require.Len(t, players.started(), 1, "cancelled waiters must not launch Voice or afplay")

	useAdmissionTimeout(t, 50*time.Millisecond)
	err = startClip(t.Context(), testClip(clipPCM))
	require.ErrorContains(t, err, "speech is busy")
	require.ErrorContains(t, err, "50ms")
	require.Len(t, players.started(), 1, "admission timeout must not launch afplay")
}

func TestVoiceTurnQueueRejectsOverflowAndHandsOff(t *testing.T) {
	useTestServer(t)
	useTurnPlayer(t)
	useShortVoiceAnswerWait(t)
	players := useStandInPlayers(t, []string{"sleep", "1s"}, []string{"ok"})

	require.NoError(t, startClip(t.Context(), testClip(clipMP3)))
	input := VoiceTTSParams{Text: "next"}
	next := callVoiceTTS(t.Context(), turnTaker, input)
	require.False(t, next.IsError)
	require.Contains(t, extractTextFromMCPResult(next), "still waiting for its turn")
	require.Len(t, players.started(), 1)

	for range 10 {
		err := startClip(t.Context(), testClip(clipPCM))
		require.ErrorContains(t, err, "speech is busy")
	}
	overflow := callVoiceTTS(t.Context(), turnTaker, input)
	require.True(t, overflow.IsError)
	require.Contains(t, extractTextFromMCPResult(overflow), "speech is busy")
	require.Len(t, players.started(), 1)

	playbackWG.Wait()
	require.Len(t, players.started(), 2)
	assert.Equal(t, "voice_tts", players.started()[1].Label)
	require.NoError(t, startClip(t.Context(), testClip(clipMP3)))
	require.Len(t, players.started(), 3)
}

func TestServerStopCancelsPendingVoiceTurn(t *testing.T) {
	useTurnPlayer(t)
	players := useStandInPlayers(t, []string{"hang"})
	cancel := useTestServer(t)
	useShortVoiceAnswerWait(t)

	require.NoError(t, startClip(t.Context(), testClip(clipMP3)))
	result := callVoiceTTS(t.Context(), turnTaker, VoiceTTSParams{Text: "next"})
	require.False(t, result.IsError)
	require.Contains(t, extractTextFromMCPResult(result), "still waiting for its turn")

	stopPlayback(cancel)
	playbackWG.Wait()
	require.Len(t, players.started(), 1, "shutdown must not start the pending child")
}
