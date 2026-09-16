# Player UI export tooling

This directory packages the default Goradio Svelte player presentation into a
standalone starter project that station authors can customize and build outside
the main goradio frontend tree.

The exported project contains only the presentation layer. Playback, metadata,
and stream handling stay in the compiled SDK served by goradio at
`/static/assets/player-sdk.js`.

## Layout

```text
public/export_player_ui/
├── README.md
├── export_player_ui.py      # build the zip archive
├── regenerate_patches.py    # refresh patches after public/ changes
└── patches/                 # unified diffs applied during export
    ├── package.json.patch
    ├── vite.config.js.patch
    └── src/
        ├── main.ts.patch
        ├── sdk.d.ts.patch
        └── player_ui/
            └── ...
```

## Export a template zip

From `public/`:

```bash
cd public
python3 export_player_ui demo/
```

From the repo root:

```bash
python3 public/export_player_ui/export_player_ui.py demo/
```

Both commands write `demo/player_ui_template-svelte-<timestamp>.zip`.

The positional argument is the output directory. It defaults to the current
working directory when omitted:

```bash
python3 export_player_ui --help
python3 export_player_ui
```

Optional flags:

| Flag | Purpose |
| --- | --- |
| `--public-dir` | Override the goradio frontend source directory (default: `public/`) |
| `--index-html` | Use a custom `index.html` instead of the default player page |
| `--extra` | Copy extra files or directories into the exported `src/` (repeatable) |

## Exported project layout

The zip flattens the in-repo frontend into:

```text
src/
├── index.html
├── main.ts
├── player_ui/
│   ├── Artwork.svelte
│   ├── Controls.svelte
│   ├── index.ts
│   ├── MarqueeText.svelte
│   ├── Metadata.svelte
│   ├── NowPlaying.svelte
│   ├── Player.svelte
│   ├── Progress.svelte
│   ├── QueueTile.svelte
│   └── types.ts
├── sdk.d.ts
└── vite-env.d.ts
```

Root build files (`package.json`, `vite.config.js`, `tsconfig.json`, Prettier,
and ESLint config) are copied from `public/` and patched for the standalone
layout.

## How export works

1. Copy the current player page, Svelte components, and frontend config from
   `public/`.
2. Apply every file in `patches/` with GNU `patch`.
3. Zip the result.

Patches perform the important transformations:

- move `src/components/player/*` imports to `src/player_ui/*`
- inline the SDK type surface from `src/core/player/types.ts` into
  `src/player_ui/types.ts`
- switch `Player.svelte` to `window.playerSDK.initGoradioPlayer()`
- load `/static/assets/player-sdk.js` from `src/main.ts`
- add `src/sdk.d.ts` ambient declarations for the runtime SDK
- flatten `vite.config.js` for a station-local build with `./` asset base

## Regenerate patches

Run this after changing files under `public/src/components/player/`,
`public/src/core/player/types.ts`, `public/src/pages/station/player/`, or the
frontend build config:

```bash
python3 public/export_player_ui/regenerate_patches.py
```

`regenerate_patches.py` stages the current `public/` sources, computes the
desired export output, and rewrites the unified diff files in `patches/`.

Review the regenerated patch diffs before committing them.

## Developing an exported template

Inside the unzipped project:

```bash
bun install
bun run build
```

The production bundle uses relative asset URLs, which work for any station
without embedding a station ID. For development, run `bun run dev`; Vite
proxies `/static`, `/stations`, and `/version` to `http://localhost:9999`.

Build output lands in `dist/`. Point a station manifest `player_ui.root_dir` at
that directory.
