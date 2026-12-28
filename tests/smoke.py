"""No third-party test runner. Verifies Bottles launch argument edits on a temp fixture."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import yaml

ROOT = Path(__file__).resolve().parents[1]

def run() -> None:
    with tempfile.TemporaryDirectory() as d:
        data = Path(d) / "bottles"
        bottle = data / "bottles" / "Demo"
        game = bottle / "drive_c" / "Games" / "Test Game"
        (game / "Demo_Data" / "Managed").mkdir(parents=True)
        (game / "UnityPlayer.dll").write_bytes(b"test")
        stub = bytearray(128)
        stub[0:2] = b"MZ"
        stub[60:64] = (64).to_bytes(4, "little")
        stub[68:70] = bytes.fromhex("6486")
        (game / "Demo.exe").write_bytes(stub)
        for name in ("globalgamemanagers", "ScriptingAssemblies.json", "boot.config"):
            (game / "Demo_Data" / name).write_bytes(b"{}")
        (game / "Demo_Data" / "Managed" / "UnityEngine.dll").write_bytes(b"Unity")
        before = {
            "Name": "Demo", "Path": str(bottle), "Parameters": {"dxvk": True, "vkd3d": True},
            "External_Programs": {
                "wood": {"id": "wood", "path": r"C:\Games\Test Game\Demo.exe", "arguments": "--old", "dxvk": True},
                "other": {"id": "other", "path": r"C:\Other.exe", "arguments": "--keep"},
            },
        }
        config = bottle / "bottle.yml"
        config.write_text(yaml.safe_dump(before, sort_keys=False), encoding="utf-8")
        env = dict(os.environ, BOTTLES_DATA_DIR=str(data))
        def call(*args):
            subprocess.run([sys.executable, str(ROOT / "unity_bottles.py"), str(game), "--bottle", "Demo", *args], check=True, env=env)
        call("--dxvk")
        after = yaml.safe_load(config.read_text(encoding="utf-8"))
        wood = after["External_Programs"]["wood"]
        assert wood["arguments"] == "--old -force-d3d11", wood
        assert wood["dxvk"] is True, "Linux mode must preserve DXVK"
        assert after["Parameters"] == before["Parameters"]
        assert after["External_Programs"]["other"] == before["External_Programs"]["other"]
        call("--dxvk")
        assert yaml.safe_load(config.read_text(encoding="utf-8")) == after, "must be idempotent"
        call("--restore")
        assert yaml.safe_load(config.read_text(encoding="utf-8")) == before

if __name__ == "__main__":
    run()
    print("OK: only the selected program's D3D11 launch argument changes; DXVK remains enabled.")
