#!/usr/bin/env python3
"""Generate a zip archive of the Goradio Svelte player UI starter project.

The archive flattens the goradio frontend source into a station-customizable
layout that depends on the compiled player SDK served by goradio at
``/static/assets/player-sdk.js`` instead of bundling SDK source.

Configuration transformations are defined as patch files in this directory.
Source transformations are applied directly from the current public frontend
tree. Regenerate configuration patches with:

    python3 public/export_player_ui/regenerate_patches.py

See ``README.md`` in this directory for usage and layout details.
"""

from __future__ import annotations

import argparse
import shutil
import subprocess
import sys
import tempfile
import zipfile
from datetime import datetime
from pathlib import Path

# This script lives in public/export_player_ui/; the frontend tree is one level up.
TOOL_DIR = Path(__file__).resolve().parent
PUBLIC_DIR = TOOL_DIR.parent
PATCHES_DIR = TOOL_DIR / "patches"
DEFAULT_PUBLIC_DIR = PUBLIC_DIR

# Accept either current or legacy player page locations inside public/.
PLAYER_PAGE_DIRS = (
	"src/pages/station/player",
	"src/pages/station/player-svelte",
)

# Default Svelte presentation copied into the exported src/player_ui/ directory.
PLAYER_UI_SOURCE_DIR = "src/components/player"

# Frontend tooling files copied verbatim before patches run.
ROOT_CONFIG_FILES = (
	".gitignore",
	".prettierignore",
	".prettierrc",
	"bun.lock",
	"eslint.config.js",
	"package.json",
	"svelte.config.js",
	"tsconfig.json",
)


def resolve_player_page_dir(public_dir: Path) -> Path:
	"""Return the station player page directory inside the public frontend."""
	for relative in PLAYER_PAGE_DIRS:
		candidate = public_dir / relative
		if candidate.is_dir():
			return candidate
	raise FileNotFoundError(
		"Could not find a station player page under "
		+ ", ".join(PLAYER_PAGE_DIRS)
	)


def apply_patches(root: Path, allowed_paths: set[str]) -> None:
	"""Apply selected configuration patches to the export tree.

	Patches are stored under ``patches/`` and use paths relative to the exported
	project root, so ``-p1`` strips the diff's ``a/`` prefix correctly.
	"""
	for patch_path in sorted(PATCHES_DIR.rglob("*.patch")):
		relative_path = patch_path.relative_to(PATCHES_DIR).with_suffix("")
		if relative_path.as_posix() not in allowed_paths:
			continue
		result = subprocess.run(
			["patch", "-p1", "--forward", "-d", str(root), "-i", str(patch_path)],
			capture_output=True,
			text=True,
			check=False,
		)
		if result.returncode != 0:
			details = (result.stdout + result.stderr).strip()
			raise RuntimeError(f"failed to apply patch {patch_path.name}: {details}")


def iter_export_blocks(text: str) -> dict[str, str]:
	"""Index exported type and interface declarations by name."""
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
			depth = header.count("{") - header.count("}")
			index += 1
			while index < len(lines) and depth > 0:
				depth += lines[index].count("{") - lines[index].count("}")
				index += 1
			blocks[name] = "".join(lines[start:index]).rstrip() + "\n"
			continue
		index += 1
	return blocks


def extract_core_types(core_types_path: Path) -> str:
	"""Return the SDK type surface required by the exported player UI."""
	type_names = (
		"PlayerArtwork",
		"PlayerMetadata",
		"PlayerSong",
		"PlayerPlaying",
		"PlayerPlaybackState",
		"PlayerSongChangePhase",
		"PlayerSongChangeEvent",
		"PlayerSongChangeCallback",
		"PlayerSongChangeRegistration",
		"PlayerOptions",
		"PlayerQueueItem",
		"PlayerStreamMetadataRow",
		"PlayerPresentation",
		"PlayerUpdate",
		"PlayerSession",
	)
	blocks = iter_export_blocks(core_types_path.read_text(encoding="utf-8"))
	missing = [name for name in type_names if name not in blocks]
	if missing:
		raise KeyError(f"missing core player types: {', '.join(missing)}")
	return "\n".join(blocks[name].rstrip() for name in type_names) + "\n\n"


def transform_types(text: str, core_types: str) -> str:
	"""Inline current core player types into the exported types module."""
	return text.replace(
		'import type { PlayerPresentation } from "@/core/player/types";\n\n',
		core_types,
	)


def transform_player(text: str) -> str:
	"""Rewrite the player component for the server-provided SDK runtime."""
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


def transform_main(_: str) -> str:
	"""Generate the station entrypoint that loads the server-provided SDK."""
	return """\
import { mount } from "svelte";

/** Load the server-provided SDK before registering the custom element. */
const sdkURL = "/static/assets/player-sdk.js";
await import(/* @vite-ignore */ sdkURL);

/** Register the custom player presentation after the SDK is available. */
await import("@/player_ui");

import PlayerPage from "./PlayerPage.svelte";

/** Find the page mount point declared by the player HTML shell. */
const target = document.getElementById("app");
if (!target) {
	throw new Error("Missing #app mount target");
}

/** Mount the station player page component. */
mount(PlayerPage, { target });

export {};
"""


def generate_sdk_d_ts() -> str:
	"""Generate declarations for the server-provided player SDK."""
	return """\
import type { PlayerOptions, PlayerSession } from "@/player_ui/types";

declare global {
	interface Window {
		playerSDK: {
			initGoradioPlayer(options: PlayerOptions): PlayerSession;
		};
	}
}

declare module "/static/assets/player-sdk.js" {
	export function initGoradioPlayer(options: PlayerOptions): PlayerSession;
}

export {};
"""


def copy_extra_paths(src_root: Path, extra_paths: list[Path], dest_src: Path) -> None:
	"""Copy optional station assets into the exported ``src`` directory."""
	for extra in extra_paths:
		source = extra if extra.is_absolute() else src_root / extra
		if not source.exists():
			raise FileNotFoundError(f"Extra path does not exist: {source}")
		destination = dest_src / source.name
		if source.is_dir():
			shutil.copytree(source, destination)
		else:
			shutil.copy2(source, destination)


def build_export_tree(
	public_dir: Path,
	index_html: Path | None,
	extra_paths: list[Path],
) -> Path:
	"""Materialize the export project in a temporary directory.

	The returned directory contains the full standalone frontend project before it
	is zipped. Callers are responsible for deleting it when finished.
	"""
	player_page_dir = resolve_player_page_dir(public_dir)
	player_ui_source = public_dir / PLAYER_UI_SOURCE_DIR
	if not player_ui_source.is_dir():
		raise FileNotFoundError(f"Player UI source directory not found: {player_ui_source}")

	temp_dir = Path(tempfile.mkdtemp(prefix="goradio-player-ui-export-"))
	src_dir = temp_dir / "src"
	player_ui_dir = src_dir / "player_ui"
	player_ui_dir.mkdir(parents=True)

	# Page entrypoints are flattened to src/index.html and generated src/main.ts.
	index_source = index_html or (player_page_dir / "index.html")
	shutil.copy2(index_source, src_dir / "index.html")
	shutil.copy2(public_dir / "src/vite-env.d.ts", src_dir / "vite-env.d.ts")
	(src_dir / "main.ts").write_text(transform_main(""), encoding="utf-8")
	shutil.copy2(player_page_dir / "PlayerPage.svelte", src_dir / "PlayerPage.svelte")

	# Copy current presentation sources and adapt station-local import boundaries.
	core_types = extract_core_types(public_dir / "src/core/player/types.ts")
	for source in sorted(player_ui_source.iterdir()):
		text = source.read_text(encoding="utf-8")
		if source.name == "types.ts":
			text = transform_types(text, core_types)
		elif source.name == "Player.svelte":
			text = transform_player(text)
		else:
			text = text.replace("@/components/player", "@/player_ui")
			if source.name == "Metadata.svelte":
				text = text.replace("@/core/player/types", "@/player_ui/types")
		(player_ui_dir / source.name).write_text(text, encoding="utf-8")

	# The SDK declaration is generated from the current external runtime boundary.
	(src_dir / "sdk.d.ts").write_text(generate_sdk_d_ts(), encoding="utf-8")

	for config_name in ROOT_CONFIG_FILES:
		source = public_dir / config_name
		if not source.exists():
			raise FileNotFoundError(f"Missing frontend config file: {source}")
		shutil.copy2(source, temp_dir / config_name)

	shutil.copy2(public_dir / "vite.config.js", temp_dir / "vite.config.js")

	# Only configuration patches remain; source files are copied and transformed above.
	apply_patches(temp_dir, {"package.json", "vite.config.js"})

	if extra_paths:
		copy_extra_paths(public_dir, extra_paths, src_dir)

	return temp_dir


def create_zip(source_dir: Path, output_path: Path) -> None:
	"""Zip every file under ``source_dir`` using paths relative to that root."""
	output_path.parent.mkdir(parents=True, exist_ok=True)
	with zipfile.ZipFile(output_path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
		for path in sorted(source_dir.rglob("*")):
			if path.is_file():
				archive.write(path, path.relative_to(source_dir).as_posix())


def parse_args(argv: list[str]) -> argparse.Namespace:
	"""Parse command-line options for the export script."""
	parser = argparse.ArgumentParser(
		description="Generate a zip archive of the Goradio Svelte player UI starter project.",
		epilog=(
			"Example: python3 public/export_player_ui/export_player_ui.py demo/ "
			"writes demo/player_ui_template-svelte-<timestamp>.zip"
		),
	)
	parser.add_argument(
		"output_dir",
		nargs="?",
		type=Path,
		default=Path("."),
		help="Directory to write player_ui_template-svelte-<timestamp>.zip (default: .)",
	)
	parser.add_argument(
		"--public-dir",
		type=Path,
		default=DEFAULT_PUBLIC_DIR,
		help=f"Path to goradio's public frontend directory (default: {DEFAULT_PUBLIC_DIR})",
	)
	parser.add_argument(
		"--index-html",
		type=Path,
		help="Optional custom index.html to include instead of the default player page",
	)
	parser.add_argument(
		"--extra",
		action="append",
		default=[],
		type=Path,
		help="Optional file or directory to copy into src/ (repeatable)",
	)
	return parser.parse_args(argv)


def main(argv: list[str]) -> int:
	"""Export the player UI project and write the requested zip archive."""
	args = parse_args(argv)
	public_dir = args.public_dir.resolve()
	output_dir = args.output_dir.resolve()
	timestamp = datetime.now().strftime("%Y%m%d%H%M%S")
	output_path = output_dir / f"player_ui_template-svelte-{timestamp}.zip"

	if not public_dir.is_dir():
		print(f"error: public directory not found: {public_dir}", file=sys.stderr)
		return 1

	temp_dir: Path | None = None
	try:
		temp_dir = build_export_tree(
			public_dir=public_dir,
			index_html=args.index_html.resolve() if args.index_html else None,
			extra_paths=[path.resolve() for path in args.extra],
		)
		create_zip(temp_dir, output_path)
	except (FileNotFoundError, OSError, RuntimeError) as error:
		print(f"error: {error}", file=sys.stderr)
		return 1
	finally:
		if temp_dir is not None:
			shutil.rmtree(temp_dir, ignore_errors=True)

	print(output_path)
	return 0


if __name__ == "__main__":
	raise SystemExit(main(sys.argv[1:]))
