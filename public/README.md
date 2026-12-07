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

| File                        | Role                                         |
| --------------------------- | -------------------------------------------- |
| `dist/assets/index.js`      | Custom element + Icecast runtime             |
| `dist/assets/player-sdk.js` | Standalone headless player SDK               |
| `dist/assets/index.css`     | Default player styles                        |
| `dist/assets/*` (hashed)    | Codec and worker chunks loaded by `index.js` |

Keep the entire `assets/` folder together. `index.js` loads the hashed chunks
by relative path. Copying only `index.js` will break playback.

The Go server serves this dist under `/static/`. When `public/dist/` exists on
disk (for example after `bun run build`), the running server uses those files
without recompiling Go. Release binaries still embed `dist/` as a fallback.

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

| Attribute              | Purpose                                                                   |
| ---------------------- | ------------------------------------------------------------------------- |
| `station-id`           | Station id. If omitted, taken from `/stations/{id}/player` or `?station=` |
| `stream` or `endpoint` | Listen URL. If omitted, `{origin}/stations/{id}/listen`                   |
| `station-name`         | Label until `/info` supplies `display_name`                               |

The bundle includes Icecast playback, artwork, now-playing metadata, progress,
diagnostics, and the upcoming-song queue.

The listen stream and `GET /version` must be reachable from the page. Same
origin as goradio is the simple case. A vanilla app on another origin should
proxy `/stations` and `/version` to the Go server, or the browser will block
the stream.

## 2. Headless API in your own markup

The standalone headless SDK is available as
`/static/assets/player-sdk.js`. It registers `GoradioPlayer` on
`window.playerSDK` and can be loaded by custom station pages without copying
or bundling SDK source. Only an `<audio>` element and a listen URL are
required. Render the rest from `onPresentation`.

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

```html
<script type="module" src="/static/assets/player-sdk.js"></script>
<script type="module">
	const { GoradioPlayer } = window.playerSDK;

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
</script>
```

`onPresentation` is the snapshot for title, byline, artwork, buffering,
progress, diagnostics, and the up-next queue. Types live in
The SDK is compiled from `src/core/player/` and served by goradio at
`/static/assets/player-sdk.js`.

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
src/pages/station/player/        default page that registers the element
```

Custom station UIs can load `player-sdk.js` at runtime and keep the SDK
completely outside their own source tree. The default custom element remains
bundled in `dist/assets/index.js`.

## CSS-only station themes

A station can customize the default player without creating a custom HTML page
or building a Svelte project. Point `player_ui.root_dir` at a directory
containing only a stylesheet and set `player_ui.stylesheet`:

```yaml
player_ui:
    root_dir: ./player_theme
    stylesheet: theme.css
```

`stylesheet` and `index_name` are mutually exclusive: use `stylesheet` for a
CSS-only theme or `index_name` for a fully custom player site.

The station route serves the embedded player and injects the stylesheet after
the default player styles. The stylesheet is available below the same
`/stations/{id}/player/` path. Use the documented `--player-*` CSS variables
for stable theme customization; custom selectors may depend on the player
markup.

## Development hot reload

For live frontend development, run the Go server and Vite in separate
terminals:

```bash
# terminal 1
go run ./cmd --stations-root demo --listen-port 9999

# terminal 2
cd public
bun run dev
```

Open the Vite entrypoint directly:

```text
http://localhost:5173/src/pages/station/player/index.html?station=lithu
```

The `station` query parameter selects the station because the Vite URL does
not have the Go server's `/stations/{id}/player` path. Vite proxies
`/stations/*` and `/version` to the Go server, so playback and station data
continue to come from the backend.

Edits to Svelte, TypeScript, and CSS files are applied through Vite hot module
replacement without rebuilding or restarting the Go server. The Go-served
`/stations/{id}/player` route still uses the embedded production bundle and
requires `bun run build` followed by a Go server restart to pick up frontend
changes.
