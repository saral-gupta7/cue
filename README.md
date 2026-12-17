<div align="center">

# ● cue

**ffmpeg, minus the man page.**

A calm terminal UI for the ffmpeg jobs you actually do: convert, compress, trim,
gif, resize, filter, merge and more. Pick a file, pick a few options, watch it run.
The real ffmpeg command is always on screen, so you learn as you go.

[Website](https://cue.srlgpta.xyz) · [Install](#install) · [Operations](#operations) · [Scripting](#scripting)

</div>

```
  ● cue                                              ffmpeg 7.1 ✓

  what are we doing today?

  ▸ convert     change format · mp4 mkv webm mov mp3 wav …
    compress    smaller file, same look · by quality or target size
    trim        cut a clip by start / end
    gif         clip → crisp gif with an optimised palette
    …
```

## Install

cue drives [ffmpeg](https://ffmpeg.org), so install that first (`brew install ffmpeg`). Then:

```sh
# Go (1.26+)
go install github.com/saral-gupta7/cue/cmd/cue@latest

# Script: macOS / Linux, latest release into ~/.local/bin
curl -fsSL https://cue.srlgpta.xyz/install.sh | sh

# Or grab an archive for macOS, Linux or Windows:
# https://github.com/saral-gupta7/cue/releases
```

`cue doctor` checks that ffmpeg is there and what your build supports.

## Usage

```sh
cue                 # open the UI in the current folder
cue clip.mov        # open the UI with a file ready to go
cue compress        # jump straight to an operation
```

**Home**: type to filter, `enter` to pick. **Picker**: media files only, newest first,
with a live preview of each file's details; `←` goes up a folder, `~` jumps home.
**Options**: `↑↓` to move, `←→` to change, `enter` to run (or `ctrl+r` from anywhere).
**Done**: `o` open, `f` show in folder, `n` feed the result into another operation,
`c` copy the ffmpeg command.

Outputs land next to the input with a descriptive suffix (`talk-trim.mp4`,
`talk-small.mp4`) and cue never overwrites a file unless you ask it to.

## Operations

| | |
|---|---|
| `convert` | mp4 · mkv · webm · mov · mp3 · m4a · opus · flac · wav, re-encode or instant stream copy |
| `compress` | by quality level, or to a target size in MB (25 for Discord, 16 for WhatsApp); h264 or h265 |
| `trim` | fast (instant, keyframe) or precise (frame-accurate) cuts |
| `audio` | extract to any audio format, remove the audio track, or normalise loudness (EBU R128) |
| `gif` | two-pass palette gifs that don't look like 1998 |
| `resize` | 2160p → 360p presets or a custom width; portrait-aware |
| `speed` | 0.25× – 4× with audio kept in sync and in pitch |
| `rotate` | 90° either way, 180°, mirror, flip |
| `filter` | colour looks (bw, sepia, warm, cool, vintage, vivid) and effects (blur, sharpen, denoise, grain, vignette), on their own or combined |
| `merge` | join clips: *safe* re-encodes anything together, *fast* concatenates instantly |
| `frames` | a thumbnail, a 4×4 contact sheet, or a still every n seconds |
| `subtitles` | embed a toggleable track, or burn in (needs ffmpeg with libass) |
| `info` | streams, codecs, bitrates, everything ffprobe knows |

## Scripting

Every operation is also a plain subcommand. Options are flags, defaults are sensible.

```sh
cue compress talk.mov --size 25
cue trim talk.mp4 --start 1:10 --end 2:45 --mode precise
cue gif demo.mp4 --start 3 --length 4 --width 640
cue filter clip.mp4 --look vintage --effect grain
cue convert *.wav --format mp3            # runs once per file
cue merge intro.mp4 main.mp4 outro.mp4 -o final.mp4
cue resize clip.mp4 --to 720p --dry-run   # just print the ffmpeg command
cue info clip.mp4 --json
```

Run `cue <operation> --help` for every flag.

## License

MIT
