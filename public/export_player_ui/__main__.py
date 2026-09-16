"""Allow running this directory as a script: ``python3 export_player_ui``."""

from __future__ import annotations

import importlib.util
import sys
from pathlib import Path


def _load_cli_module():
	"""Load export_player_ui.py without clashing with this package name."""
	path = Path(__file__).resolve().parent / "export_player_ui.py"
	spec = importlib.util.spec_from_file_location("goradio_export_player_ui_cli", path)
	if spec is None or spec.loader is None:
		raise ImportError(f"unable to load export CLI from {path}")
	module = importlib.util.module_from_spec(spec)
	spec.loader.exec_module(module)
	return module


if __name__ == "__main__":
	raise SystemExit(_load_cli_module().main(sys.argv[1:]))
