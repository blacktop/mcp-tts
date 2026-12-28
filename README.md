<p align="center">
  <a href="https://github.com/blacktop/mcp-tts"><img alt="mcp-tts Logo" src="https://raw.githubusercontent.com/blacktop/mcp-tts/main/docs/logo.webp" height="200" /></a>
  <h1 align="center">mcp-tts</h1>
  <h4><p align="center">MCP Server for TTS (Text-to-Speech)</p></h4>
  <p align="center">
    <a href="https://mcptoplist.com/server/mcp.so%2Fmcp-tts%2Fblackto" alt="Actions">
          <img src="https://mcptoplist.com/badge/mcp.so%2Fmcp-tts%2Fblacktop.svg" /></a>
    <a href="https://github.com/blacktop/mcp-tts/actions" alt="Actions">
          <img src="https://github.com/blacktop/mcp-tts/actions/workflows/go.yml/badge.svg" /></a>
    <a href="https://github.com/blacktop/mcp-tts/releases/latest" alt="Downloads">
          <img src="https://img.shields.io/github/downloads/blacktop/mcp-tts/total.svg" /></a>
    <a href="https://github.com/blacktop/mcp-tts/releases" alt="GitHub Release">
          <img src="https://img.shields.io/github/release/blacktop/mcp-tts.svg" /></a>
    <a href="http://doge.mit-license.org" alt="LICENSE">
          <img src="https://img.shields.io/:license-mit-blue.svg" /></a>
</p>
<br>

## What? 🤔

Adds Text-to-Speech to things like Claude Desktop and Cursor IDE.  

It registers the existing TTS tools, plus `voice_tts` when `voice-say` is available on `PATH`:
 - `say_tts` 
 - `voice_tts` (when available)
 - `elevenlabs_tts`
 - `google_tts`
 - `openai_tts`

### `say_tts`

Uses the macOS `say` binary to speak the text with built-in system voices

### `voice_tts`

Uses the local `voice-say` CLI from [Voice](https://github.com/blacktop/Voice) to run Qwen3-TTS through MLX. Voice needs no API key and keeps text and audio on the Mac. The model reloads for every invocation, so startup typically takes several seconds; prefer it for summaries and announcements rather than time-critical alerts.

The tool is registered only when `voice-say` is resolvable on `PATH`. Optional parameters are:

- `voice`: preset voice `Ryan` or `Aiden`
- `tier`: `small` for faster 0.6B synthesis or `large` for higher-quality 1.7B synthesis
- `style`: free-text delivery guidance
- `describe`: free-text voice design; forces the 1.7B model and cannot be combined with `voice`

Voice plays audio directly and does not support `--output-dir`; with `--no-play`, calls fail without launching `voice-say`.

> [!WARNING]
> The Voice repository is currently private and will be released publicly soon, so the link requires access for now.

### `elevenlabs_tts`

Uses the [ElevenLabs](https://elevenlabs.io/app/speech-synthesis/text-to-speech) text-to-speech API to speak the text with premium AI voices

### `google_tts`

Uses Google's [Gemini TTS models](https://ai.google.dev/gemini-api/docs/speech-generation) to speak the text with 30 high-quality voices. Available voices include:

**Achernar, Achird, Algenib, Algieba, Alnilam, Aoede, Autonoe, Callirrhoe, Charon, Despina, Enceladus, Erinome, Fenrir, Gacrux, Iapetus, Kore, Laomedeia, Leda, Orus, Puck, Pulcherrima, Rasalgethi, Sadachbia, Sadaltager, Schedar, Sulafat, Umbriel, Vindemiatrix, Zephyr, Zubenelgenubi**

### `openai_tts`

Uses OpenAI's [Realtime API](https://developers.openai.com/api/docs/guides/realtime) to speak the text with 10 voices:

- **alloy** (Warm, conversational, modern)
- **ash** (Confident, assertive, slightly textured)
- **ballad** (Gentle, melodious, slightly lyrical)
- **coral** (Cheerful, fresh, upbeat)
- **echo** (Neutral, calm, balanced)
- **sage** (Soothing, empathetic, reassuring)
- **shimmer** (Bright, animated, playful)
- **verse** (Versatile, expressive)
- **marin** and **cedar** (the two voices OpenAI recommends for best quality)

Supports two models:
- **gpt-realtime-2.1-mini** - Default
- **gpt-realtime-2.1** - Larger model

OpenAI retires `tts-1`, `tts-1-hd` and `gpt-4o-mini-tts` on 6 January 2027, so this tool no longer accepts them, nor the `fable`, `nova` and `onyx` voices, which the Realtime API does not offer.

A Realtime model is conversational, so the tool instructs it to read the text word for word. Check the result on text where exact wording matters.

Additional features:
- Speed control from 0.25x to 1.5x (default: 1.0x)
- Custom voice instructions (e.g., "Speak in a cheerful and positive tone") via parameter or `OPENAI_TTS_INSTRUCTIONS` environment variable

## Configuration

### Rex speaking indicator

When an agent starts mcp-tts inside a [Rex](https://www.superlogical.com/rex/docs/) terminal, playback reports an independent working record titled **🔊 Speaking** using Rex's [program-status protocol](https://www.superlogical.com/rex/docs/build/program-status). Each playback clears its own record when it finishes, including failures and cancellation. Voice's record also covers model startup because `voice-say` handles synthesis and playback together.

Rex controls how records appear. Its documented tab behavior is a generic working indication on unfocused tabs; a second working record may be indistinguishable from Codex's existing activity. Receiving the record does not guarantee a separate Speaking label or speaker icon. Check the unfocused tab and Activity view in the installed Rex client before relying on either presentation.

For a visible tab-label marker, opt in with `mcp-tts --rex-tab-label`. This requires the `rex` CLI, a local Unix Rex server, and full inherited Rex session/block IDs. The server resolves the pane's exact window, temporarily prefixes its explicit label with **🔊**, and restores the original after the last overlapping playback. For an automatically named window, it uses the speaking terminal's title and then restores automatic naming; if no usable terminal title is available, it leaves the automatic label alone. Other mcp-tts processes and panes sharing that tab coordinate through private, per-user files in `/tmp`. Long labels are shortened only while marked. A detected manual rename relinquishes ownership until the overlapping playback finishes.

The existing independent OSC records remain enabled by default. A process crash or failed cleanup can leave the marker until the next opted-in playback in that tab; that playback recovers abandoned leases and preserves the saved original label. If the saved state is lost or corrupt, correct the label manually. Rex has no compare-and-set operation, so a manual rename made between the integration's final label read and write can still be overwritten.

Before using the new automatic-title behavior, stop or quiesce all older mcp-tts processes sharing a Rex tab, then start the upgraded instances. A rolling restart with v0.1.48 does not preserve overlap coordination for automatic titles.

The MCP server must inherit `REX_SESSION`, `REX_BLOCK`, and its controlling terminal. A detached or shared MCP server without that terminal cannot identify the caller's pane, so status reporting is disabled there. Speech still works normally.

For Codex, append `"REX_SESSION"`, `"REX_BLOCK"`, and `"REX_SERVER"` to the existing `env_vars` list under your `[mcp_servers.<name>]` entry in `config.toml`. Keep any provider variables already listed there. Launch Codex with `--no-daemon` inside Rex so its MCP child retains that terminal, then restart the MCP connection after changing the configuration. Rexurrect's Codex launcher already supplies `--no-daemon`.

### Sequential vs Concurrent TTS

By default, mcp-tts serializes speech so agents take turns.

In a macOS GUI (Aqua) session, sequential speech uses Voice when `voice-say --help` lists
`--play`. Voice coordinates speech with dictation. Speech waits while you dictate, and a
recorded clip interrupted by dictation starts again from the beginning. Voice handles playback
timing because only it knows when a turn starts or restarts.

- Each server runs one turn-taking `voice-say` child at a time. One more request can wait to
  start it. Further requests return "speech is busy" without starting another player.
- A recorded clip waits up to 45 seconds for its local turn and the shared lock. Once launched, it can
  wait for dictation without a server deadline. If Voice fails at startup, the server tries
  `afplay`. A busy queue never triggers that fallback.
- A `voice_tts` call can answer while waiting or speaking. If Voice hangs, the turn stays
  occupied until the process exits.

**Speech lock.** Sequential playback uses the same lock in Aqua and Background sessions.
Voice holds it while waiting for dictation and while speaking. If startup fails, `afplay`
inherits the same lock. Every mcp-tts process of a user shares the kernel file lock on `speech.lock`
in the `mcp-tts` folder of the user cache directory (`~/Library/Caches` on macOS,
`%LocalAppData%` on Windows). The kernel releases it when its last holder exits.

- A request waits up to 45 seconds for the lock. A "speech is busy" error names the recorded
  holder, which may be stale. The lock does not guarantee arrival order.
- Server-timed players have a playback budget based on audio duration or text length, capped
  at 15 minutes. An overrun triggers termination followed by a kill if needed. If the player
  still cannot be reaped within five seconds, the server reports failure. A surviving player
  retains the speech lock and may require manual intervention.
- If a server is killed while speaking, its player keeps the lock until it stops making sound (macOS) or is ended with the server (Windows), so the next speaker does not talk over it. On macOS this covers players the server starts directly. Speech routed through a GUI login session from a background session is not covered: a server killed mid-speech there can still be talked over.
- On macOS, the server attempts a short stack sample of an overrunning player in `~/Library/Caches/mcp-tts/incidents/` (the newest ten are kept; they contain no speech text). Sampling is best effort and never delays termination.

**Upgrading**: restart every MCP client after upgrading. Servers from v0.1.49 and earlier use a different lock in `/tmp`. They keep running the old code until restarted and do not coordinate with the new lock, so old and new servers can speak over each other.

To allow concurrent TTS operations (multiple speeches playing simultaneously):

**Environment Variable:**
```bash
export MCP_TTS_ALLOW_CONCURRENT=true
```

**Command Line Flag:**
```bash
mcp-tts --sequential-tts=false
```

> **Note:** Concurrent TTS may result in overlapping audio that's difficult to understand. Use this option only when you explicitly want multiple TTS operations to run simultaneously.

### Suppressing "Speaking:" Output

By default, TTS tools echo the requested text in a message like "Speaking: [text]".
Use either setting below to suppress the text.

**Environment Variable:**
```bash
export MCP_TTS_SUPPRESS_SPEAKING_OUTPUT=true
```

**Command Line Flag:**
```bash
mcp-tts --suppress-speaking-output
```

With suppression enabled, `voice_tts` returns "Speech completed" on completion. If the
45-second reply timer expires first, it reports "Speech pending" without echoing the text.

### Playback Volume

Speech plays at half volume by default (`0.5`). Speech voices are rendered close to full scale, so at full amplitude they play louder than most other audio at the same system volume. Set any value above 0 and at most 1:

**Environment Variable:**
```bash
export MCP_TTS_VOLUME=0.3
```

**Command Line Flag:**
```bash
mcp-tts --volume 0.3
```

`1` is full level. `say_tts` and the cloud voices play through the same player (`afplay` on macOS). `say_tts` renders each clip to a file before playing it, so every macOS voice, Siri voices included, drops by the same amount. `voice_tts` passes it to `voice-say` when the installed version lists a `--volume` option in `voice-say --help`; older versions play at full level. Saved audio files keep full level.

### Saving Audio to Disk

Save TTS audio output to files instead of (or in addition to) playing them:

**Environment Variables:**
```bash
export MCP_TTS_OUTPUT_DIR=/path/to/audio    # Save audio files to this directory
export MCP_TTS_NO_PLAY=true                  # Skip playback, only save (optional)
```

**Command Line Flags:**
```bash
mcp-tts --output-dir /path/to/audio          # Save and play
mcp-tts --output-dir /path/to/audio --no-play  # Save only, no playback
```

Files are saved with unique names: `tts_{timestamp}_{hash}.{ext}`

| Provider | Format |
|----------|--------|
| macOS say | AIFF |
| Voice | Playback only |
| ElevenLabs | MP3 |
| Google TTS | WAV |
| OpenAI TTS | WAV |

## Getting Started

### Install

```bash
go install github.com/blacktop/mcp-tts@latest
```

```bash
❱ mcp-tts --help

TTS (text-to-speech) MCP Server.

Provides multiple text-to-speech services via MCP protocol:

• say_tts - Uses macOS built-in 'say' command (macOS only)
• voice_tts - Uses local Qwen3-TTS through voice-say (when available on PATH)
• elevenlabs_tts - Uses ElevenLabs API for high-quality speech synthesis
• google_tts - Uses Google's Gemini TTS models for natural speech
• openai_tts - Uses OpenAI's TTS API with various voice options

Each tool supports different voices, rates, and configuration options.
Requires appropriate API keys for cloud-based services.

Designed to be used with the MCP (Model Context Protocol).

Usage:
  mcp-tts [flags]

Flags:
  -h, --help                       help for mcp-tts
      --no-play                    Skip playback, only save (requires --output-dir)
      --output-dir string          Save audio files to directory (env: MCP_TTS_OUTPUT_DIR)
      --rex-tab-label              Temporarily prefix the exact Rex tab label with 🔊 during playback
      --sequential-tts             Enforce sequential TTS (prevent concurrent speech) (default true)
      --suppress-speaking-output   Suppress 'Speaking:' text output
  -v, --verbose                    Enable verbose debug logging
      --volume float               Playback volume, above 0 and at most 1 (env: MCP_TTS_VOLUME) (default 0.5)
```

### Configuration

#### [Claude Desktop](https://claude.ai/download)

Add to `~/Library/Application Support/Claude/claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "say": {
      "command": "mcp-tts",
      "env": {
        "ELEVENLABS_API_KEY": "********",
        "ELEVENLABS_VOICE_ID": "EXAVITQu4vr4xnSDxMaL",
        "GOOGLE_AI_API_KEY": "********",
        "OPENAI_API_KEY": "********",
        "OPENAI_TTS_INSTRUCTIONS": "Speak in a cheerful and positive tone",
        "MCP_TTS_SUPPRESS_SPEAKING_OUTPUT": "true",
        "MCP_TTS_ALLOW_CONCURRENT": "false",
        "MCP_TTS_VOLUME": "0.5"
      }
    }
  }
}
```

#### [Claude Code](https://docs.anthropic.com/en/docs/agents-and-tools/claude-code/overview)

```bash
claude mcp add say \
  -e GOOGLE_AI_API_KEY=your_key \
  -e ELEVENLABS_API_KEY=your_key \
  -e OPENAI_API_KEY=your_key \
  -- mcp-tts
```

`say_tts` and `voice_tts` need no API key, so `claude mcp add say -- mcp-tts` is enough for local speech.

Claude Code asks before it runs a tool that no rule covers, and `claude -p` refuses it. To let the local tools speak and keep the question for the ones that send text to a provider, add this to `~/.claude/settings.json` or the project's `.claude/settings.json`:

```json
{
  "permissions": {
    "allow": ["mcp__say__say_tts", "mcp__say__voice_tts"],
    "ask": ["mcp__say__elevenlabs_tts", "mcp__say__google_tts", "mcp__say__openai_tts"]
  }
}
```

`mcp__say__*` covers every tool of the server. The `say` in these names is the name given to `claude mcp add`.

#### [Codex CLI](https://platform.openai.com/docs/guides/mcp)

```bash
codex mcp add say \
  --env GOOGLE_AI_API_KEY=your_key \
  --env ELEVENLABS_API_KEY=your_key \
  --env OPENAI_API_KEY=your_key \
  -- mcp-tts
```

Codex runs the local tools without asking. It asks before each cloud tool, because those send text to a provider, and `codex exec` refuses them. To allow one, add it to `~/.codex/config.toml`:

```toml
[mcp_servers.say.tools.openai_tts]
approval_mode = "approve"
```

With Voice turn-taking enabled, `voice_tts` answers within 45 seconds even if it is still
waiting or speaking. Otherwise it waits for speech to finish, and Codex cancels a tool
after 60 seconds. For long text in that case, add the timeout setting below to the table
that `codex mcp add` wrote.

```toml
[mcp_servers.say]
command = "mcp-tts"
tool_timeout_sec = 300 # add this line
```

#### Protocol versions

Claude Code (checked with 2.1.357) and Codex (checked with 0.180.0) both use MCP 2026-07-28 with this server. Neither needs a feature flag for it. Clients that only know the older `initialize` handshake work as before.

#### [Gemini CLI](https://github.com/google/gemini-cli)

```bash
gemini mcp add say mcp-tts \
  -e GOOGLE_AI_API_KEY=your_key \
  -e ELEVENLABS_API_KEY=your_key \
  -e OPENAI_API_KEY=your_key
```

Or manually add to `~/.gemini/settings.json` (or `.gemini/settings.json` in project root):

```json
{
  "mcpServers": {
    "say": {
      "command": ["mcp-tts"],
      "env": {
        "GOOGLE_AI_API_KEY": "..."
      }
    }
  }
}
```

#### Environment Variables

- `ELEVENLABS_API_KEY`: Your ElevenLabs API key (required for `elevenlabs_tts`)
- `ELEVENLABS_VOICE_ID`: ElevenLabs voice ID (optional, defaults to the premade "Sarah" voice `EXAVITQu4vr4xnSDxMaL`). Free-tier API keys can only use **premade** voices — Voice Library (community/professional) voices return `402 paid_plan_required`.
- `GOOGLE_AI_API_KEY` or `GEMINI_API_KEY`: Your Google AI API key (required for `google_tts`)
- `OPENAI_API_KEY`: Your OpenAI API key (required for `openai_tts`)
- `OPENAI_TTS_INSTRUCTIONS`: Custom voice instructions for OpenAI TTS (optional, e.g., "Speak in a cheerful and positive tone")
- `MCP_TTS_SUPPRESS_SPEAKING_OUTPUT`: Set to "true" to suppress "Speaking:" output (optional)
- `MCP_TTS_ALLOW_CONCURRENT`: Set to "true" to allow concurrent TTS operations (optional, defaults to sequential)
- `MCP_TTS_OUTPUT_DIR`: Directory to save audio files (optional)
- `MCP_TTS_VOLUME`: Playback volume, above 0 and at most 1 (also `--volume`; optional, default 0.5). `voice_tts` uses it only with a `voice-say` that has a `--volume` option.
- `MCP_TTS_NO_PLAY`: Set to "true" to skip playback when saving (optional, requires `MCP_TTS_OUTPUT_DIR`)
- `MCP_TTS_ELICIT`: Set to "true" to enable interactive elicitation prompts (also `--elicit`; optional, default off). When off, tools use explicit arguments/defaults without prompting — recommended for agent use.

### Test

#### Test macOS TTS
```bash
❱ cat test/say.json | go run main.go --verbose

2025/03/23 22:41:49 INFO Starting MCP server name="Say TTS Service" version=1.0.0
2025/03/23 22:41:49 DEBU Say tool called request="{Request:{Method:tools/call Params:{Meta:<nil>}} Params:{Name:say_tts Arguments:map[text:Hello, world!] Meta:<nil>}}"
2025/03/23 22:41:49 DEBU Executing say command args="[--rate 200 Hello, world!]"
2025/03/23 22:41:49 INFO Speaking text text="Hello, world!"
```
```json
{"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text","text":"Speaking: Hello, world!"}]}}
```

#### Test Google TTS
```bash
❱ cat test/google_tts.json | go run main.go --verbose

2025/05/23 18:26:45 INFO Starting MCP server name="Say TTS Service" version=""
2025/05/23 18:26:45 DEBU Google TTS tool called request="{...}"
2025/05/23 18:26:45 DEBU Generating TTS audio model=gemini-3.8-flash-tts voice=Kore text="Hello! This is a test of Google's TTS API. How does it sound?"
2025/05/23 18:26:49 INFO Playing TTS audio via beep speaker bytes=181006
2025/05/23 18:26:53 INFO Speaking via Google TTS text="Hello! This is a test of Google's TTS API. How does it sound?" voice=Kore
```
```json
{"jsonrpc":"2.0","id":4,"result":{"content":[{"type":"text","text":"Speaking: Hello! This is a test of Google's TTS API. How does it sound? (via Google TTS with voice Kore)"}]}}
```

#### Test OpenAI TTS
```bash
❱ cat test/openai_tts.json | go run main.go --verbose

2025/05/23 19:15:32 INFO Starting MCP server name="Say TTS Service" version=""
2025/05/23 19:15:32 DEBU OpenAI TTS tool called request="{...}"
2025/05/23 19:15:32 DEBU Generating OpenAI TTS audio model=gpt-realtime-2.1-mini voice=coral speed=1.2 text="Hello! This is a test of OpenAI's text-to-speech API. I'm using the coral voice at 1.2x speed."
2025/05/23 19:15:34 DEBU OpenAI TTS audio data received bytes=288000
```
```json
{"jsonrpc":"2.0","id":5,"result":{"content":[{"type":"text","text":"Speaking: Hello! This is a test of OpenAI's text-to-speech API. I'm using the coral voice at 1.2x speed. (via OpenAI TTS with voice coral)"}]}}
```

#### Test the mutex behavior with multiple TTS requests

```bash
# Sequential mode (default) - speeches play one after another
cat test/sequential.json | go run main.go --verbose

# Concurrent mode - allows overlapping speech  
cat test/sequential.json | go run main.go --verbose --sequential-tts=false
```

## Skill: `speak`

This repo includes a **speak** skill that automatically announces plans, issues, and summaries aloud using TTS. It defaults to the host's macOS `say` voice, and can optionally assign distinct voices per project or message type so you can identify what is speaking from another room.

Skills follow the [Agent Skills](https://agentskills.io) open standard and work across Claude Code, Codex CLI, and Gemini CLI.

### Skill from the MCP server

The server also publishes the skill itself through the [MCP Skills extension](https://modelcontextprotocol.io/extensions/skills/overview) (`io.modelcontextprotocol/skills`), serving its files as resources under `skill://speak/`. A client that supports the extension loads the skill from the server, so it always matches the installed server version and needs no separate install.

Claude Code loads it in interactive sessions from v2.1.353, as `/say:speak`; `/mcp` lists a skill count for the server when it is active. On Team and Enterprise plans an administrator has to [turn it on](https://code.claude.com/docs/en/mcp). Use either this or an installed copy, because with both the skill is listed twice.

`claude -p` and Codex CLI (0.180.0) do not load skills from a server. For them, install the skill with one of the methods below.

### Install Skill

#### skills.sh

```bash
npx skills add https://github.com/blacktop/mcp-tts --skill speak
```

#### Claude Code

**Via Plugin Marketplace** (recommended):
```bash
claude plugin marketplace add blacktop/mcp-tts
claude plugin install speak@mcp-tts
```

**Or manually:**
```bash
mkdir -p ~/.claude/skills
git clone https://github.com/blacktop/mcp-tts.git /tmp/mcp-tts
cp -r /tmp/mcp-tts/skill ~/.claude/skills/speak
```

The skill is now available. Claude will use it automatically when relevant, or invoke directly with `/speak`.

#### Codex CLI

**Using the skill-installer** (within a Codex session):
```
$skill-installer install the speak skill from https://github.com/blacktop/mcp-tts --path skill
```

**Or manually:**
```bash
mkdir -p ~/.codex/skills
git clone https://github.com/blacktop/mcp-tts.git /tmp/mcp-tts
cp -r /tmp/mcp-tts/skill ~/.codex/skills/speak
```

Restart Codex after installing.

#### Gemini CLI

Gemini CLI uses **extensions** to bundle skills. Install this repo as an extension:

```bash
gemini extensions install https://github.com/blacktop/mcp-tts.git
```

This installs the `speak` skill.

**Or manually** (skill only):
```bash
mkdir -p ~/.gemini/skills
git clone https://github.com/blacktop/mcp-tts.git /tmp/mcp-tts
cp -r /tmp/mcp-tts/skill ~/.gemini/skills/speak
```

> **Note:** Gemini CLI skills are experimental. Enable via `/settings` → search "Skills" → toggle on.

### Shared Skills Directory (Optional)

To maintain one copy across all agents, run the install script:

```bash
git clone https://github.com/blacktop/mcp-tts.git
cd mcp-tts
./install-skill.sh
```

This copies the skill to `~/.agents/skills/speak` and creates symlinks for Claude Code, Codex CLI, and Gemini CLI.

### Verify Installation

| Agent | Command |
|-------|---------|
| Claude Code | Ask "What skills are available?" or type `/speak` |
| Codex CLI | Skills load automatically on restart |
| Gemini CLI | `gemini extensions list` or check `/settings` for skills |

### How It Works

The skill should be selected after:

- **Planning complete** - When a plan/todo list is finalized
- **Issue resolved** - When a bug fix or error is resolved
- **Summary generated** - When completing a major task
- **Long operation changes state** - When a build, test, deployment, release, research, or monitoring phase completes or fails
- **Human intervention needed** - When approval, authentication, manual action, or an exhausted retry budget blocks progress

The skill defaults to local-only speech without probing credentials. It uses `voice_tts` when Voice is installed, and `say_tts` when it is not or when `voice_tts` fails. Both avoid cloud API quotas and keep spoken content on the Mac. A stated user preference overrides this and updates the project TTS configuration unless the request is explicitly one-off. Cloud TTS is used only after an explicit user choice or saved configuration. If that cloud provider hits a quota, token, authentication, or configuration failure, automatic cloud TTS is disabled for the session and the skill uses local speech—or remains text-only when no local tool is available. It never tries the other cloud providers automatically. For local `say` identity, leave `voice` unset to use the host System Voice unless the user intentionally selected an exact installed voice.

## License

MIT
