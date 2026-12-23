# 📚 MCP TTS Server Documentation

## 🎯 **Quick Start**
- **[Main README](../README.md)** - Project overview, installation, and usage
- **[Test Suite](../test/README.md)** - Testing guide and test files

## 🔒 **Security**
- **[Security Review](security/SECURITY_REVIEW.md)** - Comprehensive security analysis and fixes
- **[Command Injection Testing](../test/README.md#security-testing)** - How to test security features

## 🛠️ **Implementation**
- **[Cancellation and Session End](implementation/cancellation.md)** - What stops speech and what lets it finish
- **[Architecture Overview](#architecture)** - System design and components

## 🧪 **Testing**
- **[Google TTS Tests](testing/google-tts-tests.md)** - Detailed Google TTS test documentation
- **[Test Suite Guide](../test/README.md)** - How to run and use tests

## 🏗️ **Architecture**

### **Core Components**
- **`cmd/root.go`** - Main MCP server with the existing TTS tools plus optional Voice registration
- **`cmd/serve.go`** - Serving over stdio, signals and shutdown
- **`cmd/playback.go`** - Speech queue and detached playback
- **`internal/playback`** - Runs and supervises one player process per utterance
- **`internal/speechlock`** - Lock that keeps separate servers from speaking at once

### **TTS Tools**
1. **`say_tts`** - macOS built-in text-to-speech (macOS only)
2. **`voice_tts`** - Local Qwen3-TTS through [`voice-say`](https://github.com/blacktop/Voice) (registered only when the binary is on `PATH`)
3. **`elevenlabs_tts`** - ElevenLabs API integration
4. **`google_tts`** - Google Gemini TTS models
5. **`openai_tts`** - OpenAI TTS API integration

### **Security Features**
- ✅ Input validation for all user inputs
- ✅ Command injection prevention

## 📊 **API Documentation**

### **Environment Variables**
```bash
# Required for respective services
export OPENAI_API_KEY="your-openai-key"
export ELEVENLABS_API_KEY="your-elevenlabs-key"  
export GOOGLE_AI_API_KEY="your-google-key"

# Optional configuration
export OPENAI_TTS_INSTRUCTIONS="Custom voice instructions"
export ELEVENLABS_VOICE_ID="custom-voice-id"
export ELEVENLABS_MODEL_ID="custom-model-id"
export MCP_TTS_VOLUME=0.5               # Playback volume, above 0 and at most 1
```

### **MCP Tools**
See [Cancellation and Session End](implementation/cancellation.md) for what cancelling a call does.

#### **say_tts** (macOS only)
```json
{
  "name": "say_tts",
  "arguments": {
    "text": "Text to speak",
    "rate": 200,
    "voice": "Alex"
  }
}
```

#### **voice_tts** (`voice-say` required on `PATH`)
```json
{
  "name": "voice_tts",
  "arguments": {
    "text": "Text to speak",
    "voice": "Ryan",
    "tier": "small",
    "style": "calm and unhurried"
  }
}
```

`voice_tts` runs locally through MLX using [`voice-say`](https://github.com/blacktop/Voice) and needs no API key. The Voice repository is currently private and will be released publicly soon, so the link requires access for now. Use `describe` instead of `voice` to synthesize a voice from a free-text description; `describe` forces the 1.7B model. Model startup takes several seconds, so the tool is best suited to summaries and announcements rather than time-critical alerts. Voice plays audio directly and does not support server audio-file saving; calls made with `--no-play` fail without launching `voice-say`.

#### **elevenlabs_tts**
```json
{
  "name": "elevenlabs_tts", 
  "arguments": {
    "text": "Text to speak"
  }
}
```

#### **google_tts**
```json
{
  "name": "google_tts",
  "arguments": {
    "text": "Text to speak",
    "voice": "Kore",
    "model": "gemini-3.8-flash-tts"
  }
}
```

#### **openai_tts**
```json
{
  "name": "openai_tts",
  "arguments": {
    "text": "Text to speak",
    "voice": "coral",
    "model": "gpt-realtime-2.1-mini",
    "speed": 1.0,
    "instructions": "Speak clearly and professionally"
  }
}
```

## 🚀 **Deployment**

### **Production Checklist**
- [ ] Set required API keys as environment variables
- [ ] Run with non-root user
- [ ] Set up log rotation
- [ ] Configure resource limits
- [ ] Monitor for security warnings
- [ ] Use process supervisor (systemd/docker)
