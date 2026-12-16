# Plugins

A station runs every `.lua` file in its `plugins_dir`. The manifest key under `plugins` is the file name without `.lua`. Each script declares `dials()`, and goradio checks those values when the station loads. While a capture is still downloading, the station plays tracks from `root_data_dir` and replaces that filler when the capture is ready to air.

The repository ships one plugin, in `plugins/`. Point `plugins_dir` at that directory, or copy the script into the station folder.

## youtube_rebroadcast

`plugins/youtube_rebroadcast.lua` builds a catalog from YouTube channels, playlists, or single videos, picks one at random, and downloads the audio with yt-dlp. The song title, uploader, channel, genre, year, and thumbnail are copied onto the track listeners see.

yt-dlp must be on `PATH`. The Docker image includes it. FFmpeg encodes the download for the station mounts.

```yaml
plugins_dir: ./plugins
plugins:
  youtube_rebroadcast:
    channel_ids:
      - "@somechannel"
      - UCxxxxxxxxxxxxxxxxxxxxxx
      - https://www.youtube.com/playlist?list=PLxxxxxxxx
      - https://www.youtube.com/watch?v=xxxxxxxxxxx
    sponsorblock: true
    sponsorblock_categories:
      - sponsor
      - intro
    oldest: 1y
    ready_queue_size: 2
    playback_speed: 1
```

### Dials

| Dial | Type | Default | Meaning |
| --- | --- | --- | --- |
| `channel_ids` | string list | required | Sources to list. A value may be a channel id, an `@handle`, or a full URL. A URL may be a channel, a playlist, or one video. |
| `sponsorblock` | bool | `true` | Cut SponsorBlock segments after the file is downloaded. |
| `sponsorblock_categories` | string list | `sponsor` | Categories passed to yt-dlp `--sponsorblock-remove`. An empty list leaves the whole video. Usual names are `sponsor`, `intro`, `outro`, `selfpromo`, `interaction`, `preview`, `music_offtopic`, and `filler`. |
| `oldest` | string | every date | Earliest upload to keep. `YYYYMMDD`, `YYYY-MM-DD`, or a duration such as `10d`, `1w`, `1mo`, or `1y`. `y` and `mo` follow the calendar. `m` is minutes. A duration is measured back from the time of each catalog refresh. |
| `ready_queue_size` | int | `2` | How many captures may be ready or still downloading at once. A value below 1 is treated as 1. |
| `playback_speed` | rate | `1` | Tempo for this plugin's items, such as `1.25` or `1.25x`. Library filler uses the station `playback_speed` instead. |

### How a pick works

The script lists every source with `yt-dlp --flat-playlist` and keeps one flat catalog for 30 minutes. Channel URLs are pointed at the uploads tab. A channel id becomes `https://www.youtube.com/channel/<id>/videos`, and an `@handle` becomes `https://www.youtube.com/@handle/videos`. A watch, short, embed, or live URL stays a single video and is not expanded into a playlist. Playlist URLs are walked in playlist order.

When `oldest` is set, the listing uses `--dateafter`. Channel scans stop at the first video older than that day. Playlists keep walking, because they are not ordered newest-first.

Each pick is a random catalog entry this process has not already submitted. Subscriber-only, premium-only, and private videos are left out. If metadata later shows a members-only lock, that id is dropped from the cached catalog. A failed pick waits five seconds and tries another video.

The download uses `yt-dlp -f bestaudio/best`. With SponsorBlock on, yt-dlp writes a file first (it skips `--sponsorblock-remove` when the output is stdout), then the host encodes that file. The capture is submitted at 48000 Hz. `submit` returns while the download is still running, and the station keeps playing filler until the file is ready.
