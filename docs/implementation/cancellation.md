# Cancellation and Session End

`say_tts`, `elevenlabs_tts`, `google_tts` and `openai_tts` create the audio, start a
player and answer. Playback then continues on its own. `voice_tts` creates and plays
the audio in one process and answers when it has finished. With Voice turn-taking
enabled in Aqua it answers after 45 seconds at the latest, even during dictation.
Cancelling the call after the answer no longer stops speech.

| Event | Pending clip | Clip player started | `voice_tts` |
|-------|------------------------|--------------------------------|-------------|
| Client cancels the call, or its timeout passes | Stops | Finishes | Stops until the tool answers |
| Client closes stdin | Stops | Server waits for it | Server waits for answered calls |
| Client signals the server (Claude Code: SIGINT, Codex: SIGTERM), or its terminal closes (SIGHUP) | Stops | Finishes; the server exits at once | Stops |
| Ctrl-C on a server run by hand, or on `cat msgs.jsonl \| mcp-tts` | Stops | Stops | Stops |

A client usually ends a session right after the last announcement and kills the server
within half a second, so on a signal the server exits and leaves the player running. The
direct `afplay` and `voice-say` clip players inherit the shared speech lock in sequential
mode and keep it until they exit. A turn-taking `voice-say` can play later because it
also inherits an open, unnamed audio file. The file disappears when the last descriptor closes.

Each server admits one turn-taking Voice child and one pending request. A pending clip
waits up to 45 seconds for the previous child and the shared lock across servers.
Cancelling that wait or finding the queue full never starts a fallback player.
A pending `voice_tts` request can remain queued after answering. The slot becomes
available when the child is reaped.

The server cannot distinguish dictation, playback and a restart inside Voice. It therefore
leaves timing to Voice, which measures recorded clips and times each playback attempt.
A stuck Voice process can occupy the turn until it is stopped. Other players keep their
server-side budgets. Closing stdin starts a separate shutdown allowance of 15 minutes
plus 30 seconds, after which the server cancels remaining work.

In an SSH session on macOS, players run as launchd jobs and stop when the server gets a
signal. On Windows, players end together with the server.
