# Subtitle Forge

**High-accuracy audio/video transcription and subtitle generation powered by ElevenLabs Scribe.**

Subtitle Forge wraps the ElevenLabs Speech-to-Text API into a battle-tested CLI pipeline that handles everything from 30-second trailers to 3-hour movies. Drop in a file or a YouTube URL, get production-ready subtitles.

> This project is a derivative of [Ajatt-Tools/elevate](https://github.com/Ajatt-Tools/elevate) by asakura42, used and redistributed under the GNU GPL v3. See [Credits](#credits) for details.

## Why Subtitle Forge

- **State-of-the-art accuracy** — ElevenLabs Scribe v2 delivers the lowest word error rate across 90+ languages, outperforming Whisper, Deepgram, and AssemblyAI on most benchmarks.
- **CJK-aware subtitle pipeline** — purpose-built for Chinese, Japanese, and Korean. Sentence splitting respects CJK punctuation, line breaking uses character-width logic, and reading speed targets are tuned per script (CJK CPS vs Latin CPS).
- **Speaker diarization** — up to 32 speakers, automatically labeled in the transcript.
- **Audio event tagging** — `[laughter]`, `[applause]`, `[music]` and other non-speech sounds are captured with accurate timestamps.
- **URL transcription** — transcribe YouTube, TikTok, or any hosted video/audio URL directly. ElevenLabs downloads the media server-side; nothing is saved locally.
- **Chunked processing** — long files are automatically split at silences (so no word is cut between chunks), transcribed in parallel, and merged back with correct timestamps. Crash recovery via state files means you never re-upload a completed chunk.
- **API key rotation** — add multiple ElevenLabs keys, each tracked with per-key usage stats. When one key hits its quota, the next one picks up automatically.
- **SOCKS5 proxy** — native SOCKS5 support for regions where ElevenLabs is not directly reachable.
- **FFmpeg progress** — real-time percentage display during audio extraction from video files.
- **Timestamp repair** — punctuation glued to the next word (`。2`, `？Harry`) is split off and re-timed, and anomalously long tokens are clamped, so subtitles neither appear seconds early nor stay up through silences.
- **Readable timing** — sentences too long for one subtitle are split at pauses and phrase boundaries instead of being cut off at the maximum duration; subtitles linger briefly after speech, short gaps are closed to avoid flicker, and subtitles never overlap.
- **Line breaking** — two-line wrapping prefers punctuation and phrase boundaries, never splits a katakana/Latin word or a number, and follows Japanese line-start/line-end rules (kinsoku).

## Quick Start

### Prerequisites

- [Go 1.21+](https://go.dev/dl/) (to build from source)
- [FFmpeg](https://ffmpeg.org/download.html) (for video files)
- An ElevenLabs API key — [sign up free](https://elevenlabs.io/app/sign-up) (4.5 hours STT/month, no credit card)

### Install

```bash
git clone https://github.com/Vulpecula1660/subtitle-forge.git
cd subtitle-forge
go build -o subtitle-forge .
```

### Add your API key

```bash
./subtitle-forge keys add sk-your-elevenlabs-key-here
```

You can add multiple keys for automatic rotation:

```bash
./subtitle-forge keys add sk-key-one
./subtitle-forge keys add sk-key-two
./subtitle-forge keys import keys.txt   # one key per line
```

### Transcribe

```bash
# Local video file (auto-extracts audio, splits if >8min, generates SRT)
./subtitle-forge transcribe movie.mkv

# YouTube URL (zero download — ElevenLabs fetches it server-side)
./subtitle-forge transcribe --url "https://www.youtube.com/watch?v=dQw4w9WgXcQ"

# Batch process a directory
./subtitle-forge batch /path/to/videos/

# Specify language for better accuracy
./subtitle-forge transcribe --language zh movie_mandarin.mkv

# Choose a specific audio stream (0-based)
./subtitle-forge transcribe --stream 1 movie_with_multiple_audio.mkv
```

### Output

For `movie.mkv`, Subtitle Forge produces:

| File | Content |
|------|---------|
| `movie.srt` | Production-ready subtitles |
| `movie.transcript.json` | Raw API response with word-level timestamps |

### Regenerate subtitles without re-transcribing

After changing `[subtitle]` settings, rebuild the subtitles from the saved transcript (no upload, no API quota):

```bash
./subtitle-forge subtitle movie.transcript.json            # → movie.srt
./subtitle-forge subtitle movie.transcript.json -f ass -t  # → movie.ass with karaoke
./subtitle-forge subtitle movie.transcript.json --fps 23.976 -o out/
```

## Configuration

On first run, Subtitle Forge creates `~/.config/subtitle-forge/config.toml` with sensible defaults:

```toml
[api]
model = "scribe_v2"
language = ""              # empty = auto-detect
diarize = true
tag_audio_events = true
timestamps_granularity = "word"

[proxy]
url = ""                   # e.g. "socks5://127.0.0.1:2080"

[subtitle]
min_duration = 0.8
max_duration = 7.0
cjk_cps = 9.0             # characters per second (CJK)
latin_cps = 21.0           # characters per second (Latin)
cjk_chars_per_line = 18
latin_chars_per_line = 42
clamp_factor = 2.5         # word duration clamping multiplier
max_word_duration = 3.0    # absolute max word duration (seconds)
linger = 0.5               # keep a subtitle up to N s after speech ends (if the gap allows)
close_gap = 0.5            # close gaps shorter than N s to 2 frames (avoids flicker)
pause_split = 1.2          # a pause longer than N s always starts a new subtitle

[processing]
split_threshold_min = 8    # split files longer than N minutes
max_concurrent_uploads = 4
max_retries = 3

[output]
save_transcript_json = true
```

## Key Management

```bash
subtitle-forge keys list           # show all keys with usage stats
subtitle-forge keys add <key>      # add and verify a key
subtitle-forge keys remove <key>   # remove a key
subtitle-forge keys import <file>  # bulk import from file
```

Keys are stored in `~/.config/subtitle-forge/keys.json` with per-key usage tracking (request count, total audio seconds, last used timestamp). Keys rotate automatically — when one hits its quota, the next active key takes over.

## Architecture

```
cmd/             CLI commands (cobra)
internal/
  api/           ElevenLabs HTTP client, retry logic, error classification
  config/        TOML config with auto-creation
  engine/        Orchestrator: probe → extract → split → upload → merge → generate
  keys/          Multi-key manager with round-robin rotation and usage tracking
  media/         FFmpeg wrapper: probe, extract, split, transcode, progress
  proxy/         SOCKS5 dialer integration
  subtitle/      Pipeline: word splitting → duration clamping → sentence merging → SRT
  util/          CJK detection, time formatting
```

## Tech Stack

| Component | Technology |
|-----------|-----------|
| Language | Go |
| STT API | ElevenLabs Scribe v1/v2 |
| CLI | [Cobra](https://github.com/spf13/cobra) |
| Config | [TOML](https://github.com/BurntSushi/toml) |
| Media | FFmpeg/ffprobe |
| Proxy | `golang.org/x/net/proxy` (SOCKS5) |

## Known Limitations

- **ElevenLabs merged token bug** — Scribe occasionally merges sentence-ending punctuation with the next word (e.g., `？Harry。`), and the token then spans the pause between the sentences. Subtitle Forge splits these tokens and estimates the word's timing from the token end, which is accurate to within a few hundred milliseconds. Tracked upstream at [elevenlabs-python#607](https://github.com/elevenlabs/elevenlabs-python/issues/607).
- **Non-deterministic results** — the STT model may return slightly different transcripts for the same audio across API calls. Use the `seed` parameter (planned) for reproducibility.
- **URL mode skips chunking** — `--url` sends the full URL to ElevenLabs; local chunking does not apply. Files up to 10 hours / 3 GB are supported by the API.

## Credits

Subtitle Forge is based on [Ajatt-Tools/elevate](https://github.com/Ajatt-Tools/elevate), originally created by asakura42 and contributors, and is distributed under the same license (GNU GPL v3).

This fork adds and changes the following:

- Silence-aware chunk splitting (split points chosen at pauses, with offsets derived from probed chunk durations).
- `subtitle` command to regenerate SRT/ASS from a saved transcript without re-transcribing.
- Merged-token splitting and timestamp repair.
- Per-character duration clamping that preserves drawn-out CJK syllables.
- Display timing improvements: lingering, gap closing, long-pause splitting, and overlap prevention.
- Phrase-aware two-line wrapping with Japanese kinsoku rules.
- Millisecond-rounded SRT/ASS timestamps.
- Renamed the module, CLI, and config paths to `subtitle-forge`.

The original project and this derivative are free software; you may redistribute and/or modify them under the terms of the GNU General Public License as published by the Free Software Foundation, either version 3 of the License, or (at your option) any later version.

## License

[GNU General Public License v3.0](LICENSE)
