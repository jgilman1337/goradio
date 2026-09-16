#!/usr/bin/env python3
"""Generate a zip archive of the Goradio Svelte player UI starter project.

The archive flattens the goradio frontend source into a station-customizable
layout that depends on the compiled player SDK served by goradio at
``/static/assets/player-sdk.js`` instead of bundling SDK source.

Transformations are defined as patch files in this directory. Regenerate them
from the current public frontend tree with:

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


def apply_patches(root: Path) -> None:
	"""Apply every embedded unified diff patch to the export tree.

	Patches are stored under ``patches/`` and use paths relative to the exported
	project root, so ``-p1`` strips the diff's ``a/`` prefix correctly.
	"""
	for patch_path in sorted(PATCHES_DIR.rglob("*.patch")):
		result = subprocess.run(
			["patch", "-p1", "--forward", "-d", str(root), "-i", str(patch_path)],
			capture_output=True,
			text=True,
			check=False,
		)
		if result.returncode != 0:
			details = (result.stdout + result.stderr).strip()
			raise RuntimeError(f"failed to apply patch {patch_path.name}: {details}")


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

	# Page entrypoints are flattened to src/index.html and src/main.ts.
	index_source = index_html or (player_page_dir / "index.html")
	shutil.copy2(index_source, src_dir / "index.html")
	shutil.copy2(public_dir / "src/vite-env.d.ts", src_dir / "vite-env.d.ts")
	shutil.copy2(player_page_dir / "main.ts", src_dir / "main.ts")

	# Presentation components keep their source content; patches rewrite imports.
	for source in sorted(player_ui_source.iterdir()):
		shutil.copy2(source, player_ui_dir / source.name)

	for config_name in ROOT_CONFIG_FILES:
		source = public_dir / config_name
		if not source.exists():
			raise FileNotFoundError(f"Missing frontend config file: {source}")
		shutil.copy2(source, temp_dir / config_name)

	shutil.copy2(public_dir / "vite.config.js", temp_dir / "vite.config.js")

	# Patches flatten paths, inline SDK types, and wire up the external runtime.
	apply_patches(temp_dir)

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
