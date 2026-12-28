#!/usr/bin/env bash
# Linux / Bottles: set this Unity game to D3D11 at program launch; do not uninstall DXVK.
set -eu
SELF_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
exec python3 "$SELF_DIR/unity_bottles.py" "$@"