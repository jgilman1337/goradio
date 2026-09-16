# Goradio player

The default station player is a Svelte custom element:

```html
<goradio-player station-name="My station"></goradio-player>
```

It includes Icecast playback, artwork, now-playing metadata, progress, stream
diagnostics, and the upcoming-song queue. Station-specific pages can import
the reusable components from `src/components/player/`.

The headless runtime remains framework-independent. Vanilla JavaScript or
another framework can import `src/core/player/main.ts` and provide its own
DOM bindings; Svelte is only the default presentation layer.

## Custom station frontends

Station users should not import raw `.svelte` files from the Go server. Svelte
components must be compiled as part of the player distribution first. The Go
server's role is to serve compiled bundles and station endpoints; it does not
render Svelte.

The player is exposed at three levels.

### 1. Drop-in custom element

For station owners using plain HTML:

```html
<script type="module" src="/static/assets/goradio-player.js"></script>

<goradio-player station-id="lithu" stream="/stations/lithu/listen"></goradio-player>
```

This is the easiest integration. The compiled bundle contains the Svelte
presentation, tested Icecast playback, reconnect behavior, metadata parsing,
buffer handling, and Media Session integration. Station authors customize
attributes and CSS without depending on internal component files.

### 2. Svelte package

Station authors already building with Svelte can use the public packages:

```ts
import { Player } from "@goradio/player-svelte";
import { createPlayer } from "@goradio/player-core";
```

The intended package architecture is:

```text
@goradio/player-core
  └── framework-independent playback and metadata logic

@goradio/player-svelte
  └── reusable Svelte components using the core

goradio-player.js
  └── standalone compiled custom-element bundle
```

The core owns reconnection, buffering, metadata, and audio behavior. Svelte
components render state and forward user actions, so station authors do not
need to reimplement playback behavior.

### 3. Headless API

Advanced station authors can build completely custom pages:

```ts
import { createPlayer } from "@goradio/player-core";

const player = createPlayer({
	stationId: "lithu",
	streamUrl: "/stations/lithu/listen",
	startupBufferSeconds: 3,
	startupBufferTimeoutSeconds: 12,
});

player.on("metadata", (track) => {
	// Render custom station UI.
});

player.on("statechange", (state) => {
	// Render custom controls and status.
});
```

`startupBufferSeconds` controls how much audio is collected before playback
starts. `startupBufferTimeoutSeconds` limits how long the player waits before
starting with less than the requested buffer. Both default to `3` and `12`
seconds respectively and can be tuned per station or frontend.

For the current source tree, the equivalent headless entry point is
`src/core/player/main.ts`, and its shared types are in
`src/core/player/types.ts`. The package names above describe the stable public
distribution boundary; internal `.svelte` files are not that boundary.

For the existing `PlayerUi` flow, the practical design is:

- The default page uses the bundled Svelte custom element.
- Custom station HTML imports the same compiled `goradio-player.js`.
- Svelte station developers use the Svelte and core packages.
- The playback core remains one shared, tested implementation.

## Source layout

- `src/pages/station/player-svelte/index.html` — default station player page
- `src/pages/station/player-svelte/main.ts` — Svelte custom-element bootstrap
- `src/core/player/` — framework-independent Icecast playback runtime
- `src/components/player/` — reusable Svelte player components, styles, and custom element

Build the embedded assets with:

```bash
bun install
bun run build
```

## Development hot reload

Run the Go server normally, then start Vite in a second terminal:

```bash
# terminal 1
go run ./cmd --stations-root demo --listen-port 9999

# terminal 2
cd public
bun run dev
```

Open the Vite development page for a station:

```text
http://localhost:5173/src/pages/station/player-svelte/index.html?station=lithu
```

Vite serves the Svelte source files and provides HMR. Requests to
`/stations/*` are proxied to the Go server, so station API and stream
endpoints continue to work. The Go-served `/stations/{id}/player` route still
uses the embedded production bundle and is intended for production-like
testing.
