"""Emit the package matrix and expected release artifact count for Actions."""
import json
from pathlib import Path

manifest = Path(__file__).resolve().parent.parent / "openwrt" / "targets.json"
config = json.loads(manifest.read_text(encoding="utf-8"))
jobs = []
seen = set()
for version, package_format in config["releases"].items():
    for device in config["targets"]:
        arch = device["arch"]
        if isinstance(arch, dict):
            arch = arch[version]
        key = (version, arch)
        if key in seen:
            raise SystemExit(f"Duplicate package architecture for OpenWrt {version}: {arch}")
        seen.add(key)
        jobs.append({"version": version, "format": package_format, "target": device["target"], "arch": arch})

print("matrix=" + json.dumps({"include": jobs}, separators=(",", ":")))
print(f"bundle_count={len(jobs)}")
