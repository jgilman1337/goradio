# Now playing demos

Browser demos for goradio stations: ICY metadata, artwork, progress, and queue
display. Start here if you are building a listener UI or debugging what the
station sends versus what the browser actually plays.

## Quick start

Terminal 1 — goradio (from repo root):

```bash
go run cmd/main.go --stations-root demo --listen-port 9999 -L debug
```

Terminal 2 — static file server for this folder:

```bash
python3 -m http.server 8765 --directory demo/now_playing
```

Open [http://127.0.0.1:8765/bare-minimum-demo.html](http://127.0.0.1:8765/bare-minimum-demo.html).

A station that omits codec fields on a mount encodes **MP3 at 192 kbps / 44100 Hz**.
Stations may declare several Icecast-style mounts under `audio_streams`. Clients
select one with `?stream=<name>` on `/listen` and `/playing`. Omitting `?stream=`
uses the mount marked `default: true`, or the first `audio_streams` map entry
when none is marked default.

Default stream URL in the demo:

`http://localhost:9999/stations/lithu/listen` (Opus) or
`http://localhost:9999/stations/lithu/listen?stream=mp3_192`

Related API (derived from the listen URL):

`GET http://localhost:9999/stations/lithu/playing?stream=mp3_192`

Related API (derived from the listen URL):

`GET http://localhost:9999/stations/lithu/playing`

## Demo files

| File | Purpose |
|------|---------|
| `bare-minimum-demo.html` | Minimal listener UI focused on **heard** accuracy (ICY at playback). Includes buffer/lag diagnostics. **Read the streaming limits section below before interpreting stats.** |
| `demo.html` | Fuller demo with more UI surface area. |
| `extract_image.html` | Utility for pulling embedded artwork from streams. |

---

## Progressive HTTP streaming limits (read this)

This section separates **wall-rate streaming** (what goradio guarantees) from
**progressive HTTP client behavior** (what the browser may still retain). If you
skip it, buffer stats are easy to misread.

### Bottom line

goradio publishes at the **nominal byte rate**: at X kbps the stream delivers
about **X/8 kilobytes per wall second** (192 kbps → ~24 KB/s). During normal
playback the “Buffer” stat should **not climb steadily**; if it does, the server
is outpacing wall time.

A single long-lived progressive HTTP stream into a browser `<audio>` element can
still hold a **large one-time backlog** (connect burst, rebuffer, no segment
trim). That is separate from steady growth while you are listening.

goradio publishes one continuous encoded stream over HTTP (`/listen`),
Icecast-style, with in-band ICY metadata. The browser plays it through
IcecastMetadataPlayer into a normal HTML audio element. There is **no** segment
playlist (HLS/DASH), **no** automatic live-edge trim, and **no** reconnect on
song boundaries — one TCP/HTTP body stays open for the whole session.

### Two different buffers (do not confuse them)

#### Server queue (goradio, ~2 seconds)

Each HTTP listener has a small bounded queue inside `HTTPStream`
(`pkg/stream`). The station publishes ~1 second chunks and paces outbound audio
near real time. If a client stops reading from that queue long enough, goradio
disconnects it.

**This cap does not limit what the browser keeps after decoding.**

See `HTTPConfig.QueueDuration` and the “Client-side buffer” section in
`pkg/stream/http.go`.

#### Browser buffer (what “Buffer” shows in the demo)

After bytes leave the server they are decoded into the audio element’s media
buffer. The demo computes:

```
buffered.end − currentTime
```

That is decoded audio that has arrived but **not yet been played**. It does
**not** include audio you already heard (that is behind `currentTime`, though
the browser may still hold it in memory until it evicts it).

### Why the browser buffer grows on a long session

Download and playback are **decoupled**. The server *intends* to send about one
second of audio per second of wall time, but once bytes reach the browser
nothing in this protocol requires the client to stay at the live edge. Any
surplus — even fractions of a second — **accumulates** for as long as the same
connection stays open.

Common ways surplus appears:

1. **Connect / late join** — New listeners receive a short burst of
   already-encoded audio (codec headers plus recent chunks) before steady-state
   pacing begins.

2. **Song boundaries** — goradio can flush its own server-side queues at a track
   change, but bytes already in the browser pipeline (especially the tail of
   the previous song) stay in the element. Each boundary can leave a little
   extra decoded audio waiting ahead of the speakers.

3. **Browser policy** — Players keep extra decoded audio for rebuffer protection.
   They do not aggressively discard unplayed live-stream data the way HLS players
   drop old segments.

4. **Long single connection** — Listening for an hour without reloading gives
   small surpluses time to compound into minutes. For example **~180 s after
   ~60 minutes is expected behavior** on this stack, not a surprise failure.

So if Buffer reads 180 s, the server has already **transmitted** roughly three
minutes more audio than your speakers have consumed on this connection. You are
hearing the broadcast delayed by about that amount on the wire timeline, even
when title/artwork/metadata match what you hear (see below).

### Live edge vs what you hear

| Source | What it represents |
|--------|-------------------|
| `GET /listen` + ICY at playback | What the listener **hears** (after browser buffer delay) |
| `GET /playing` (`position`, `song_epoch`, `current`) | Station **live edge** (encoder playhead **now**) |
| Browser `buffered.end − currentTime` | Unplayed decoded audio **ahead of the speakers** |

**`/playing` is not “now playing in your ears”** on a long-lived progressive
HTTP connection. It is the station schedule and playhead. A listener can be
minutes behind while still on the same URL.

**`song_epoch`** increments each time the station rewinds the playhead to a new
track. It counts server-side track starts, not “songs you finished hearing.”
When server epoch = client epoch + 1, the station has started the next song
while you still hear the previous one in the browser backlog.

### What the bare-minimum demo shows

#### Buffer (live stat)

Unplayed decoded audio ahead of the speakers (`buffered.end − currentTime`).
Expect this to **climb** on long sessions.

#### Lag (top stat, snapshot)

Buffer size recorded at the last ICY song boundary — a snapshot, not a live
server comparison. Shows how far ahead the download was when the last track
started.

#### Debug line (`server · client · buffer · server lag · epochs`)

- **server** / **client** — Extrapolated `/playing` playhead vs ICY-driven scrub
  position within the current song.
- **buffer** — Same as the Buffer stat.
- **server lag** — Server minus client position when songs match (or cross-song
  math when the server epoch is one ahead). When Buffer is huge, this is often
  large too.
- **epochs** — Server `song_epoch` vs client epoch from heard ICY metadata.
  “Same song” with matching epochs means you are on the intended track.

#### Progress bar, title, artwork, metadata ribbon

Driven by **ICY metadata at playback time** (what you actually hear). They
intentionally do **not** follow `/playing` ahead of the buffer.

#### Up next tiles

From `/playing` `queue.next` only (station scheduling).

#### “Buffered ahead” ICY table

Metadata blocks **downloaded** but not yet reached in playback — a separate
queue from Up next.

#### Current Time

Wall clock time spent listening (not song position).

### What goradio controls

- Encode format and bitrate
- ICY metadata blocks and MP3/Ogg in-band tags
- Station playhead and `song_epoch`
- Wall-rate publish pacing at the configured kbps (`publishedChunkPace` in the stream worker)
- Per-client HTTP queue (~2 s) before bytes hit the wire
- Server-side queue flush at song boundaries
- `/playing` and WebSocket snapshots

### What goradio does **not** control

- Browser decode buffer depth
- Whether the browser discards old decoded audio
- How far behind the live edge a listener remains after tens of minutes on one
  URL

**Wall-rate pacing prevents steady backlog growth during playback, but progressive
HTTP alone does not guarantee a bounded client buffer** (no sliding window like HLS).

### What would change the limitation

Staying near the live edge requires a **different delivery contract**, for
example:

- **HLS/DASH live** with a short sliding window (player drops old segments)
- **Periodic reconnect** to `/listen` (blunt; resets buffer and metadata state)
- **Client seek-to-live** inside the buffered range (trims backlog; changes what
  is heard — the bare-minimum demo deliberately does not do this)
- **Low-latency protocols** (WebRTC, LL-HLS, etc.)

The bare-minimum demo prioritizes **heard UI accuracy** (ICY at playback) and
honest diagnostics over fighting the format.

### Debug console

In the browser devtools console on `bare-minimum-demo.html`:

```javascript
debugStreamLag()
```

Returns raw audio element, client, and server snapshot objects for inspection.

---

## bare-minimum-demo design choices

These are intentional; do not “fix” them without changing the delivery model:

- **`IcecastMetadataPlayer` `bufferLength: 3`** — Waits for ~3 s of decoded
  audio before starting playback so the client keeps up at wall-rate delivery.
- **Artwork and title from ICY only** — Not from the 15 s `/playing` poll, so
  UI does not jump ahead of what you hear.
- **Up next from `/playing`** — Station queue scheduling, separate from the ICY
  “Buffered ahead” metadata table.
- **`/playing` polled for diagnostics only** — Load, every 15 s, and at ICY
  song boundaries; not used to drive heard UI at boundaries.

---

## Further reading in this repo

- `pkg/stream/http.go` — Package doc, “Client-side buffer (progressive HTTP
  limitation)”
- `internal/http/stations/playing.go` — `PlayingResponse` documents live edge
  vs progressive HTTP listener lag
- `internal/station/stream_clock.go` — Why publish pacing exists (avoid FFmpeg
  burst into browser buffers)
