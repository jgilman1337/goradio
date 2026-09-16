# Goradio player

The player runtime is served as an embedded, protected asset at:

```text
/static/assets/player.js
```

Users can provide their own HTML and CSS under `public/`. Those files override
the embedded page and styles, but cannot replace matching embedded JavaScript
assets.

## Custom HTML

Only the audio element and stream endpoint are required. Every other element
is optional and may be omitted or passed as `null`.

```html
<audio id="stream"></audio>
<input id="url" value="/stations/lithu/listen?stream=mp3_192" />

<script type="module">
	import { GoradioPlayer } from "/static/assets/player.js";

	new GoradioPlayer({
		elements: {
			audio: document.querySelector("#stream"),
			endpoint: document.querySelector("#url"),
			artwork: null,
			metadata: null,
			metadataQueue: null,
		},
	});
</script>
```

The instance exposes live station data:

```js
player.stationID; // "lithu"
player.manifest; // Latest /info response
player.playing; // Latest /playing response
await player.refetch(); // Refreshes manifest and playing
```

Pass `onUpdate` to receive refreshed values:

```js
new GoradioPlayer({
	elements,
	onUpdate: ({ stationID, manifest, playing }) => {
		console.log(stationID, manifest, playing);
	},
});
```

The complete element map is:

| Element               | Required                       | Purpose                   |
| --------------------- | ------------------------------ | ------------------------- |
| `audio`               | yes                            | Audio output element      |
| `endpoint`            | yes, or use `options.endpoint` | Stream URL input          |
| `artwork`             | no                             | Current artwork image     |
| `byline`              | no                             | Artist and album text     |
| `buffer`              | no                             | Buffered-audio display    |
| `cover`               | no                             | Play/pause click target   |
| `duration`            | no                             | Track duration display    |
| `elapsed`             | no                             | Track position display    |
| `fill`                | no                             | Progress fill element     |
| `lag`                 | no                             | Boundary lag display      |
| `lagDebug`            | no                             | Diagnostic text           |
| `listeningTime`       | no                             | Total listening time      |
| `metadata`            | no                             | Current metadata display  |
| `metadataQueue`       | no                             | Upcoming-song display     |
| `playButton`          | no                             | Play/pause button         |
| `streamMetadataQueue` | no                             | Buffered metadata display |
| `title`               | no                             | Current title text        |

The player does not query element IDs, class names, or document-global
selectors. All styling and markup decisions belong to the caller.

## Source layout

- `src/pages/station/player/index.html` — default station player page
- `src/pages/station/player/main.js` — public constructor and initializer exports
- `src/pages/station/player/session.js` — stateful playback session
- `src/pages/station/player/events.js` — DOM event binding and cleanup
- `src/pages/station/player/timers.js` — timeout and animation-frame scheduling
- `src/pages/station/player/utils.js` — stateless metadata, formatting, and buffer helpers
- `src/pages/station/player/styles.css` — default player UI styles
- `src/components/player/` — Svelte player component spike and creator-facing custom element

Build the embedded assets with:

```bash
bun install
bun run build
```

Build the isolated Svelte spike with:

```bash
bun install
bun run build:svelte-spike
```

The spike exposes a `<goradio-player>` custom element so station pages can
reuse the component boundary without importing Svelte directly.
