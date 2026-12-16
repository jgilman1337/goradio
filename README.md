<p align="center">
  <img src="assets/logo.png" alt="goradio" width="180">
</p>

<h1 align="center">goradio</h1>

<p align="center">
  A self-hosted internet radio server. Point it at a folder of stations, and it encodes a live stream for each one.
</p>

goradio reads a library of audio files, keeps a queue, and publishes continuous listener mounts encoded with FFmpeg. Each station is a directory with a YAML manifest. The process watches that tree and starts, stops, or restarts a station when its manifest appears, disappears, or changes, without a process restart.

Listeners get an Icecast-style stream, now-playing metadata, and a built-in web player. A station can also pull audio from Lua plugins (the included one rebroadcasts YouTube audio with yt-dlp) and fall back to the local library while a capture is still downloading.

## What you get

- One process, many stations, each with its own library, artwork, and player.
- Listener mounts in MP3, AAC, or Opus. A station can publish more than one mount and mark one as the default.
- ICY metadata on the stream, plus Icecast `7.html` / `status-json.xsl` and SHOUTcast `/stats` and `/nextsongs` for existing clients.
- A now-playing JSON endpoint and a WebSocket that pushes song changes, queue updates, and vote-skip tallies.
- Vote to skip. A song advances when at least two thirds of current listeners have voted. One person listening can skip on their own.
- Optional idle skip: after the station has had no listeners for a configured duration, the next listener starts the following song.
- Download of the song that is on air.
- Artwork from embedded tags, a fallback image, or a generated wordmark when no image is set. ImageMagick does the conversion.
- An installable web player (home, station list, and station pages) and a way to replace or theme that player per station.
- Lua source plugins with dials declared by the script and filled in from the manifest.

## Requirements

| Tool | Used for |
| --- | --- |
| Go 1.25 | The server |
| [Bun](https://bun.sh) | Building the embedded player |
| FFmpeg | Analysis, transcoding, and plugin captures |
| ImageMagick | Artwork conversion and wordmarks |
| yt-dlp | Only if a station uses `plugins/youtube_rebroadcast.lua` |

Docker builds do not need Go or Bun on the host. The image ships Alpine, FFmpeg, ImageMagick, yt-dlp, and a static binary. See [DOCKER.md](DOCKER.md).

## Run it

Copy the example config and edit `stations_root` so it names a directory of station folders:

```sh
cp config.example.yml config.yml
go run ./cmd
```

The server loads `./config.yml` from the working directory. `-config` (or `-c`) and `GORADIO_CONFIG` select another file. `GORADIO_*` environment variables override values from the file. With the example defaults the process listens on `0.0.0.0:8080`.

`make build` compiles the player and the binary into `build/goradio`. `make run` is `go run ./cmd`.

### A station

Put each station in its own directory under `stations_root`. The directory needs a `*.goradio.yml` manifest and the audio it names. The server re-reads the tree about once a second. A manifest that stops parsing leaves the previous station on air and is not retried until that file's bytes change.

```text
stations/
  rock/
    rock.goradio.yml
    rock_songs/
    cover.jpg
    rock_site/
      theme.css
```

```yaml
id: rock
display_name: Rock Music
description: Rock music, all day.
genre: rock
root_data_dir: ./rock_songs
artwork:
  fallback_path: ./cover.jpg
  width: 512
  height: 512
audio_streams:
  mp3_192:
    display_name: MP3 192kbps
    format: MP3
    bitrate: "192"
    sample_rate: "44100"
    default: true
  opus_192:
    display_name: Opus 192kbps
    format: OPUS
    bitrate: "192"
    sample_rate: "48000"
player_ui:
  root_dir: ./rock_site
  stylesheet: theme.css
```

`root_data_dir`, artwork paths, `plugins_dir`, and `player_ui.root_dir` are relative to the manifest file. Omitted codec fields default to MP3 at 192 kbps and 44100 Hz. Opus mounts are encoded at 48000 Hz.

Other manifest fields worth knowing:

| Field | Effect |
| --- | --- |
| `unlisted` | Omit the station from the public list. The station URL still works. |
| `playback_speed` | Tempo for library and filler tracks, such as `1.25` or `1.25x`. Listeners still play the stream at 1x. |
| `auto_skip_idle` | How long the station must be empty before the next listener skips the paused song. `12h` and `1w` are valid. Years and months are not. |
| `queues.prev_queue_size` / `queues.next_queue_size` | How much history and how much upcoming audio to keep. |
| `plugins_dir` and `plugins` | Lua sources and the dial values for each script. |

A CSS-only theme sets `player_ui.stylesheet`. A fully custom player site sets `player_ui.index_name` instead. Those two are mutually exclusive. `player_ui.show_nav: false` hides the site navbar on that station's page.

## HTTP

| Method and path | What it is |
| --- | --- |
| `GET /` | Site shell: about page, station list, and station pages |
| `GET /stations` | Station list. Browsers get the page; other clients get JSON of listed stations |
| `GET /stations/{id}` | Station page |
| `GET /stations/{id}/player` | Player document, themed or replaced by that station's `player_ui` |
| `GET /stations/{id}/info` | Station manifest |
| `GET /stations/{id}/listen` | Audio stream. `?stream=` selects a mount name |
| `GET /stations/{id}/playing` | Now playing |
| `GET /stations/{id}/ws` | Now-playing WebSocket |
| `GET /stations/{id}/download` | Current song file |
| `POST /stations/{id}/voteskip` | One listener's skip vote |
| `GET /stations/{id}/7.html`, `/status-json.xsl`, `/stats`, `/nextsongs` | Icecast and SHOUTcast status |
| `GET /version` | Server version |

## Plugins

A station with `plugins_dir` runs every `.lua` file in that directory. Each script declares `dials()`, and the manifest supplies values under `plugins.<script name>`. While a plugin item is downloading, the station plays the local library as filler and replaces it when a capture is ready.

The included scripts and their manifest dials are described in [PLUGINS.md](PLUGINS.md).

The Lua module is `goradio`. Scripts can log, sleep, HTTP GET, run a process, and `submit` a capture (`argv` plus an optional FFmpeg filter) with title, artist, and artwork.

## Player

The default player is a compiled custom element, `<goradio-player>`, served from the Go process. Svelte is only the source of that bundle. Station pages can also load the headless SDK and render their own markup, or ship a stylesheet that themes the default player through `--player-*` variables.

Build and integration details are in [public/README.md](public/README.md).

For frontend work, run the server and Vite separately. Vite proxies `/stations` and `/version` to the Go process:

```sh
go run ./cmd
```

```sh
cd public && bun run dev
```

Then open `http://localhost:5173/src/pages/station/player/index.html?station=rock`.

## Docker

`docker compose -f docker-compose.example.yml up --build` builds and starts a local container. Mount `config.yml` at `/app/config.yml` and the station tree at the path `stations_root` resolves to inside `/app`. The container port must match `listen.port`.

Building an image on one machine and loading it on another, including an old amd64 CPU (`GOAMD64=v1`), is covered in [DOCKER.md](DOCKER.md).
