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

| Flag           | Purpose                                                               |
| -------------- | --------------------------------------------------------------------- |
| `--public-dir` | Override the goradio frontend source directory (default: `public/`)   |
| `--index-html` | Use a custom `index.html` instead of the default player page          |
| `--extra`      | Copy extra files or directories into the exported `src/` (repeatable) |

## Exported project layout

The zip flattens the in-repo frontend into:

```text
src/
├── index.html
├── main.ts
├── PlayerPage.svelte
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

1. Copy the current player page shell, `PlayerPage.svelte`, presentation
   components, and frontend config from
   `public/`.
2. Rewrite source imports, inline the current SDK types, and generate the
   station entrypoint and SDK declarations directly from those sources.
3. Apply configuration patches with GNU `patch`.
4. Zip the result.

Only configuration requires patches:

- `vite.config.js` is flattened for a station-local build with `./` asset base.
- `package.json` removes the bundled runtime dependency because the server
  provides the SDK.

## Regenerate patches

Run this after changing the frontend build config or package dependencies:

```bash
python3 public/export_player_ui/regenerate_patches.py
```

`regenerate_patches.py` rewrites the configuration patches in `patches/`.
Player source changes are picked up directly by the exporter and do not require
patch regeneration.

Review the regenerated patch diffs before committing them.

## Developing an exported template

Inside the unzipped project:

```bash
bun install
bun run build
```

The production bundle uses relative asset URLs, which work for any station
without embedding a station ID. Goradio serves the complete build directory
under `/stations/{id}/player/`, including root files such as `footer.json` and
nested assets. For development, run `bun run dev`; Vite proxies `/static`,
`/stations`, and `/version` to `http://localhost:9999`.

Build output lands in `dist/`. Point a station manifest `player_ui.root_dir` at
that directory. To include additional root-level site files such as
`footer.json`, place them in the exported project's `public/` directory; Vite
copies that directory into the root of `dist/`.
