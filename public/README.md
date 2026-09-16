# Goradio player

The default station player is a compiled custom element. Svelte is only the
default presentation layer. Station pages must not import raw `.svelte` files
from the Go server; the server serves compiled bundles and station endpoints.

Build those bundles from this directory:

```bash
bun install
bun run build
```

From the repo root, `make build-frontend` does the same. Output lands in
`public/dist/`. The files a vanilla app needs are:

| File | Role |
| --- | --- |
| `dist/assets/index.js` | Custom element + Icecast runtime |
| `dist/assets/index.css` | Default player styles |
| `dist/assets/*` (hashed) | Codec and worker chunks loaded by `index.js` |

Keep the entire `assets/` folder together. `index.js` loads the hashed chunks
by relative path. Copying only `index.js` will break playback.

The Go server embeds this dist and serves it under `/static/`.

## 1. Drop-in custom element

Use the packaged files as a black box. No bundler and no Svelte required.

Serve `dist/assets/` (or load them from a running goradio at `/static/assets/`)
and put the tag in your HTML:

```html
<!doctype html>
<html lang="en">
	<head>
		<meta charset="utf-8" />
		<title>My station</title>
		<link rel="stylesheet" href="/static/assets/index.css" />
		<script type="module" src="/static/assets/index.js"></script>
	</head>
	<body>
		<goradio-player
			station-id="lithu"
			station-name="Lithuanian Radio"
			stream="/stations/lithu/listen"
		></goradio-player>
	</body>
</html>
```

The element reads these attributes:

| Attribute | Purpose |
| --- | --- |
| `station-id` | Station id. If omitted, taken from `/stations/{id}/player` or `?station=` |
| `stream` or `endpoint` | Listen URL. If omitted, `{origin}/stations/{id}/listen` |
| `station-name` | Label until `/info` supplies `display_name` |

The bundle includes Icecast playback, artwork, now-playing metadata, progress,
diagnostics, and the upcoming-song queue.

The listen stream and `GET /version` must be reachable from the page. Same
origin as goradio is the simple case. A vanilla app on another origin should
proxy `/stations` and `/version` to the Go server, or the browser will block
the stream.

## 2. Headless API in your own markup

There is no separate headless file in `dist`. Import the playback core from
this repo and let **your** bundler compile it. Only an `<audio>` element and a
listen URL are required. Render the rest from `onPresentation`.

```html
<audio id="audio"></audio>
<img id="art" alt="" hidden />
<h1 id="title"></h1>
<p id="byline"></p>
<div id="progress">
	<span id="elapsed"></span>
	<span id="duration"></span>
</div>
<button id="play" type="button">Play</button>
```

```js
import { GoradioPlayer } from "./path-to-goradio/public/src/core/player/main.ts";

const audio = document.querySelector("#audio");
const art = document.querySelector("#art");
const title = document.querySelector("#title");
const byline = document.querySelector("#byline");
const elapsed = document.querySelector("#elapsed");
const duration = document.querySelector("#duration");
const play = document.querySelector("#play");

const player = new GoradioPlayer({
	endpoint: "/stations/lithu/listen",
	audioElement: audio,
	startupBufferSeconds: 3,
	startupBufferTimeoutSeconds: 12,
	onPlaybackStateChange: (state) => {
		play.textContent = state === "playing" ? "Pause" : "Play";
	},
	onPresentation: (ui) => {
		title.textContent = ui.title;
		byline.textContent = ui.byline;
		elapsed.textContent = ui.elapsed;
		duration.textContent = ui.duration;
		art.hidden = ui.artworkHidden;
		if (ui.artworkSrc) {
			art.src = ui.artworkSrc;
		}
	},
});

player.start();

play.addEventListener("click", () => {
	if (audio.paused) {
		void audio.play();
		return;
	}
	audio.pause();
});
```

`onPresentation` is the snapshot for title, byline, artwork, buffering,
progress, diagnostics, and the up-next queue. Types live in
`src/core/player/types.ts` (`PlayerPresentation`, `PlayerOptions`).

`startupBufferSeconds` is how much audio to collect before audible start.
`startupBufferTimeoutSeconds` is how long to wait before starting with less.
Defaults are `3` and `12`.

Optional `elements` still exist so older custom HTML can hand the session DOM
nodes to write. Prefer `onPresentation` for new pages.

Call `player.destroy()` when the page tears down the player.

## 3. Svelte in this repo

Station UIs already built with Svelte can import components from
`src/components/player/` **in a project that compiles Svelte**. That is not a
vanilla integration.

```text
src/core/player/          framework-independent Icecast runtime (GoradioPlayer)
src/components/player/    default Svelte presentation and <goradio-player>
src/pages/station/player-svelte/  default page that registers the element
```

Published npm names such as `@goradio/player-core` are the intended future
boundary. They are not shipped yet. Today the core entry is
`src/core/player/main.ts` and the packaged custom element is
`dist/assets/index.js`.

## Development hot reload

Run the Go server, then Vite:

```bash
# terminal 1
go run ./cmd --stations-root demo --listen-port 9999

# terminal 2
cd public
bun run dev
```

Open:

```text
http://localhost:5173/src/pages/station/player-svelte/index.html?station=lithu
```

Vite proxies `/stations/*` and `/version` to the Go server. The Go-served
`/stations/{id}/player` route still uses the embedded production bundle.
