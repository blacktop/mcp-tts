# Cancellation and Session End

`say_tts`, `elevenlabs_tts`, `google_tts` and `openai_tts` create the audio, start a
player and answer. Playback then continues on its own. `voice_tts` creates and plays
the audio in one process and answers when it has finished.

| Event | Speech not started yet | Playing, tool already answered | `voice_tts` |
|-------|------------------------|--------------------------------|-------------|
| Client cancels the call, or its timeout passes | Stops | Finishes | Stops |
| Client closes stdin | Stops | Finishes; the server waits for it | Stops |
| Client signals the server (Claude Code: SIGINT, Codex: SIGTERM), or its terminal closes (SIGHUP) | Stops | Finishes; the server exits at once | Stops |
| Ctrl-C on a server run by hand, or on `cat msgs.jsonl \| mcp-tts` | Stops | Stops | Stops |

A client usually ends a session right after the last announcement and kills the server
within half a second, so on a signal the server exits and leaves the player running. The
player keeps the speech lock until it exits, and other servers wait for it.

While the server runs, each player has a time budget and is stopped when it exceeds it. A
player that outlives its server has none. If one hangs, later calls fail after 45 seconds
with "speech is busy" and the player's process ID, and that process has to be ended by
hand.

In an SSH session on macOS, players run as launchd jobs and stop when the server gets a
signal. On Windows, players end together with the server.
