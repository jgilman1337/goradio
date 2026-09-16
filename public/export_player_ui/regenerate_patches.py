#!/usr/bin/env python3
"""Regenerate export patches from the goradio public frontend source tree.

This is a maintainer script. It stages the current ``public/`` sources, computes
the desired standalone export output, and writes unified diff files into
``patches/`` for ``export_player_ui.py`` to apply at zip-build time.

Run after changing:

- ``public/src/components/player/*``
- ``public/src/core/player/types.ts``
- ``public/src/pages/station/player/*``
- ``public/vite.config.js`` or ``public/package.json``

See ``README.md`` for the full export workflow.
"""

from __future__ import annotations

import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

PUBLIC_DIR = Path(__file__).resolve().parents[1]
PATCH_DIR = Path(__file__).resolve().parent / "patches"

# SDK types copied out of public/src/core/player/types.ts into player_ui/types.ts.
CORE_TYPE_NAMES = (
	"PlayerArtwork",
	"PlayerSong",
	"PlayerPlaying",
	"PlayerPlaybackState",
	"PlayerOptions",
	"PlayerQueueItem",
	"PlayerStreamMetadataRow",
	"PlayerPresentation",
	"PlayerUpdate",
	"PlayerSession",
)


def generate_sdk_d_ts() -> str:
	"""Declare the runtime SDK surface exposed by ``player-sdk.js``.

	The generated file is added by patch because it does not exist in the main
	frontend tree.
	"""
	lines = [
		'import type { PlayerOptions, PlayerSession } from "@/player_ui/types";',
		"",
		"declare global {",
		"\tinterface Window {",
		"\t\tplayerSDK: {",
		"\t\t\tinitGoradioPlayer(options: PlayerOptions): PlayerSession;",
		"\t\t};",
		"\t}",
		"}",
		"",
		'declare module "/static/assets/player-sdk.js" {',
		"\texport function initGoradioPlayer(options: PlayerOptions): PlayerSession;",
		"}",
		"",
		"export {};",
		"",
	]
	return "\n".join(lines)


def transform_main(_: str) -> str:
	"""Replace the in-tree player registration entry with the external SDK loader."""
	lines = [
		"/** Load the server-provided SDK before registering the custom element. */",
		'const sdkURL = "/static/assets/player-sdk.js";',
		"await import(/* @vite-ignore */ sdkURL);",
		"",
		"/** Register the custom player presentation after the SDK is available. */",
		'await import("@/player_ui");',
		"",
		"export {};",
		"",
	]
	return "\n".join(lines)


def iter_export_blocks(text: str) -> dict[str, str]:
	"""Index exported type and interface declarations by name.

	Each returned block includes any preceding doc comment and trailing newline.
	"""
	lines = text.splitlines(keepends=True)
	blocks: dict[str, str] = {}
	index = 0
	while index < len(lines):
		start = index
		while index < len(lines) and not lines[index].startswith("export "):
			index += 1
		if index >= len(lines):
			break

		header = lines[index]
		if header.startswith("export interface ") or header.startswith("export type "):
			name = header.split()[2].split("{")[0].split("=")[0].strip()
			if "{" in header:
				depth = header.count("{") - header.count("}")
				index += 1
				while index < len(lines) and depth > 0:
					depth += lines[index].count("{") - lines[index].count("}")
					index += 1
			else:
				index += 1
			blocks[name] = "".join(lines[start:index]).rstrip() + "\n"
			continue
		index += 1
	return blocks


def extract_core_types(core_types_path: Path) -> str:
	"""Return the SDK type surface needed by the exported player UI."""
	blocks = iter_export_blocks(core_types_path.read_text(encoding="utf-8"))
	missing = [name for name in CORE_TYPE_NAMES if name not in blocks]
	if missing:
		raise KeyError(f"missing core player types: {', '.join(missing)}")
	return "\n".join(blocks[name].rstrip() for name in CORE_TYPE_NAMES) + "\n\n"


def transform_types(component_types: str, core_types_block: str) -> str:
	"""Inline exported SDK types into the player UI types module."""
	return component_types.replace(
		'import type { PlayerPresentation } from "@/core/player/types";\n\n',
		core_types_block,
	)


def transform_player(text: str) -> str:
	"""Rewrite the player component for the external SDK runtime."""
	text = text.replace("@/components/player", "@/player_ui")
	text = text.replace('import { initGoradioPlayer } from "@/core/player/session";\n', "")
	text = text.replace(
		'import type { PlayerOptions, PlayerPlaybackState, PlayerSession } from "@/core/player/types";\n',
		"",
	)
	text = text.replace(
		'import { type PlayerState, emptyPlayerPresentation } from "@/player_ui/types";',
		'import {\n\t\ttype PlayerOptions,\n\t\ttype PlayerPlaybackState,\n\t\ttype PlayerSession,\n\t\ttype PlayerState,\n\t\temptyPlayerPresentation,\n\t} from "@/player_ui/types";',
	)
	return text.replace(
		"const player: PlayerSession = initGoradioPlayer(playerOptions);",
		"const player: PlayerSession = window.playerSDK.initGoradioPlayer(playerOptions);",
	)


def transform_vite(text: str) -> str:
	"""Flatten the goradio Vite config for a station-local player UI build.

	Changes relative to ``public/vite.config.js``:

	- always use ``src`` as the Vite root
	- use ``./`` as the production asset base
	- proxy ``/static`` to the local goradio server during development
	- drop SDK and multi-page build inputs
	"""
	lines = text.splitlines(keepends=True)
	output: list[str] = []
	skip_until_close = False
	skip_input_block = False
	brace_depth = 0

	for line in lines:
		if 'root: command === "build"' in line:
			output.append('\troot: resolve(import.meta.dirname, "src"),\n')
			continue
		if 'base: command === "build" ? "/static/"' in line:
			output.append('\tbase: command === "build" ? "./" : "/",\n')
			continue
		if line.strip() == "proxy: {":
			output.append(line)
			output.append('\t\t\t"/static": {\n')
			output.append('\t\t\t\ttarget: "http://localhost:9999",\n')
			output.append('\t\t\t\tchangeOrigin: true,\n')
			output.append("\t\t\t},\n")
			continue
		if line.strip() == "rollupOptions: {":
			output.append(line)
			skip_input_block = True
			brace_depth = 1
			continue
		if skip_input_block:
			brace_depth += line.count("{") - line.count("}")
			if "input:" in line:
				skip_until_close = True
				continue
			if skip_until_close:
				if brace_depth <= 1 and "}" in line:
					skip_until_close = False
				continue
			output.append(line)
			if brace_depth == 0:
				skip_input_block = False
			continue
		output.append(line)

	return "".join(output)


def write_patch(before: Path, after: Path, relative: str) -> None:
	"""Write a unified diff patch for one exported file."""
	patch_path = PATCH_DIR / f"{relative}.patch"
	patch_path.parent.mkdir(parents=True, exist_ok=True)
	result = subprocess.run(
		["diff", "-u", str(before), str(after)],
		capture_output=True,
		text=True,
		check=False,
	)
	if result.returncode not in (0, 1):
		raise RuntimeError(result.stderr)
	if result.returncode == 0:
		print(f"no changes for {relative}")
		return
	lines = result.stdout.splitlines()
	lines[0] = f"--- a/{relative}"
	lines[1] = f"+++ b/{relative}"
	patch_path.write_text("\n".join(lines) + "\n", encoding="utf-8")
	print(f"wrote {patch_path}")


def write_add_patch(after: Path, relative: str) -> None:
	"""Write a unified diff patch that adds a new file."""
	patch_path = PATCH_DIR / f"{relative}.patch"
	patch_path.parent.mkdir(parents=True, exist_ok=True)
	result = subprocess.run(
		["diff", "-u", "/dev/null", str(after)],
		capture_output=True,
		text=True,
		check=False,
	)
	if result.returncode != 1:
		raise RuntimeError(result.stderr or "expected diff for new file")
	lines = result.stdout.splitlines()
	lines[0] = f"--- a/{relative}"
	lines[1] = f"+++ b/{relative}"
	patch_path.write_text("\n".join(lines) + "\n", encoding="utf-8")
	print(f"wrote {patch_path}")


def main() -> int:
	"""Regenerate all export patches from the current public frontend tree."""
	staging = Path(tempfile.mkdtemp())
	after = Path(tempfile.mkdtemp())
	try:
		# Stage the unmodified player UI sources from public/.
		player_ui = staging / "src/player_ui"
		player_ui.mkdir(parents=True)
		for source in sorted((PUBLIC_DIR / "src/components/player").iterdir()):
			if source.is_file():
				shutil.copy2(source, player_ui / source.name)

		shutil.copytree(staging, after, dirs_exist_ok=True)

		# Simple path rewrites become their own patch files.
		for name in ("Controls.svelte", "index.ts", "NowPlaying.svelte", "QueueTile.svelte"):
			path = after / "src/player_ui" / name
			path.write_text(path.read_text(encoding="utf-8").replace("@/components/player", "@/player_ui"))

		metadata = after / "src/player_ui/Metadata.svelte"
		metadata.write_text(
			metadata.read_text(encoding="utf-8")
			.replace("@/components/player", "@/player_ui")
			.replace("@/core/player/types", "@/player_ui/types")
		)

		player = after / "src/player_ui/Player.svelte"
		player.write_text(transform_player(player.read_text(encoding="utf-8")))

		core_types = extract_core_types(PUBLIC_DIR / "src/core/player/types.ts")
		types_after = after / "src/player_ui/types.ts"
		types_after.write_text(
			transform_types((staging / "src/player_ui/types.ts").read_text(encoding="utf-8"), core_types)
		)

		for relative in (
			"src/player_ui/Controls.svelte",
			"src/player_ui/index.ts",
			"src/player_ui/Metadata.svelte",
			"src/player_ui/NowPlaying.svelte",
			"src/player_ui/QueueTile.svelte",
			"src/player_ui/Player.svelte",
			"src/player_ui/types.ts",
		):
			write_patch(staging / relative, after / relative, relative)

		# main.ts is flattened from the station player page entrypoint.
		(staging / "src").mkdir(parents=True, exist_ok=True)
		shutil.copy2(PUBLIC_DIR / "src/pages/station/player/main.ts", staging / "src/main.ts")
		(after / "src/main.ts").write_text(
			transform_main((staging / "src/main.ts").read_text(encoding="utf-8")),
			encoding="utf-8",
		)
		write_patch(staging / "src/main.ts", after / "src/main.ts", "src/main.ts")

		# sdk.d.ts is export-only and therefore added via an add-file patch.
		sdk_after = after / "src/sdk.d.ts"
		sdk_after.parent.mkdir(parents=True, exist_ok=True)
		sdk_after.write_text(generate_sdk_d_ts(), encoding="utf-8")
		write_add_patch(sdk_after, "src/sdk.d.ts")

		shutil.copy2(PUBLIC_DIR / "vite.config.js", staging / "vite.config.js")
		(after / "vite.config.js").write_text(
			transform_vite((PUBLIC_DIR / "vite.config.js").read_text(encoding="utf-8")),
			encoding="utf-8",
		)
		write_patch(staging / "vite.config.js", after / "vite.config.js", "vite.config.js")

		shutil.copy2(PUBLIC_DIR / "package.json", staging / "package.json")
		shutil.copy2(PUBLIC_DIR / "package.json", after / "package.json")
		package = json.loads((after / "package.json").read_text(encoding="utf-8"))
		package.get("dependencies", {}).pop("icecast-metadata-player", None)
		(after / "package.json").write_text(json.dumps(package, indent="\t") + "\n", encoding="utf-8")
		write_patch(staging / "package.json", after / "package.json", "package.json")
	except (KeyError, OSError, RuntimeError) as error:
		print(f"error: {error}", file=sys.stderr)
		return 1
	finally:
		shutil.rmtree(staging, ignore_errors=True)
		shutil.rmtree(after, ignore_errors=True)

	return 0


if __name__ == "__main__":
	raise SystemExit(main())
