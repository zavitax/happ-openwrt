#!/usr/bin/env python3
"""End-to-end test using the real daemon, real hpwnr, and a local HTTP provider."""
import argparse
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import socket
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.request

parser = argparse.ArgumentParser()
parser.add_argument("--daemon", required=True)
parser.add_argument("--hpwnr", required=True)
args = parser.parse_args()
daemon, hpwnr = str(Path(args.daemon).resolve()), str(Path(args.hpwnr).resolve())
HWID = "b7abbb7c-78e8-4a9b-b71a-a90afe502112"
USER = "3268c8e9-38af-443c-ab5e-a00d6f7b90f2"
payload = json.dumps([{
    "remarks": "Smoke test",
    "outbounds": [{
        "tag": "proxy", "protocol": "vless",
        "settings": {"vnext": [{"address": "node.example.com", "port": 443,
                                "users": [{"id": USER, "encryption": "none"}]}]},
        "streamSettings": {"network": "tcp", "security": "tls",
                           "tlsSettings": {"serverName": "node.example.com"}},
    }],
}]).encode()
dummy = b'[{"remarks":"App not supported","outbounds":[]}]'
state = {"failed": False, "requests": 0, "headers_ok": True}


class Provider(BaseHTTPRequestHandler):
    def do_GET(self):
        state["requests"] += 1
        correct = self.headers.get("X-HWID") == HWID and self.headers.get("User-Agent") == "Happ/4.8.3"
        state["headers_ok"] &= correct
        body = payload if correct and not state["failed"] else dummy
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *unused):
        pass


provider = ThreadingHTTPServer(("127.0.0.1", 0), Provider)
threading.Thread(target=provider.serve_forever, daemon=True).start()
encrypted = subprocess.check_output(
    [hpwnr, f"http://127.0.0.1:{provider.server_port}/subscription", "crypt4"],
    text=True, timeout=15,
).strip()
assert encrypted.startswith("happ://crypt4/"), "hpwnr encryption did not produce a link"

root = Path(__file__).resolve().parent.parent / "temp"
root.mkdir(exist_ok=True)
with tempfile.TemporaryDirectory(prefix="smoke-", dir=root) as scratch:
    scratch = Path(scratch)
    machine_id = scratch / "machine-id"
    machine_id.write_text(HWID + "\n")
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    config = {
        "port": port, "hpwnr": hpwnr,
        "machine_id_file": str(machine_id), "cache_dir": str(scratch / "cache"),
        "timeout_seconds": 10, "ttl_seconds": 3600,
        "subscriptions": [{"id": "fixture", "name": "Fixture", "url": encrypted, "enabled": True}],
    }
    config_path = scratch / "config.json"
    config_path.write_text(json.dumps(config))
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

    def get(path, method="GET"):
        request = urllib.request.Request(f"http://127.0.0.1:{port}{path}", method=method)
        with opener.open(request, timeout=15) as response:
            return response.status, response.read()

    with (scratch / "daemon.log").open("w+") as log:
        process = subprocess.Popen([daemon, "-config", str(config_path)], stdout=log, stderr=log)
        try:
            deadline = time.monotonic() + 10
            while True:
                if process.poll() is not None:
                    log.seek(0)
                    raise AssertionError("daemon exited: " + log.read())
                try:
                    get("/healthz")
                    break
                except urllib.error.URLError:
                    if time.monotonic() >= deadline:
                        raise
                    time.sleep(0.1)
            _, raw = get("/sub/fixture")
            assert raw.strip() == payload.strip(), "raw payload was modified"
            assert state["headers_ok"], "User-Agent or machine-id HWID was not forwarded"
            assert state["requests"] == 1, "initial fetch was duplicated"
            get("/sub/fixture")
            assert state["requests"] == 1, "cached request hit provider"
            _, uris = get("/sub/fixture?format=uri")
            assert b"vless://" in uris and USER.encode() in uris, "URI conversion lost node"
            _, box = get("/sub/fixture?format=singbox")
            converted = json.loads(box)
            assert any(o.get("type") == "vless" and o.get("uuid") == USER for o in converted["outbounds"]), "sing-box conversion lost node"
            state["failed"] = True
            status, _ = get("/refresh?id=fixture", "POST")
            assert status == 202, "refresh was not queued"
            deadline = time.monotonic() + 10
            while True:
                _, body = get("/status")
                entry = json.loads(body)["subscriptions"][0]
                if entry.get("last_error"):
                    break
                assert time.monotonic() < deadline, "failed refresh was not reported"
                time.sleep(0.1)
            _, after = get("/sub/fixture")
            assert after == raw, "bad refresh replaced good cache"
            assert len(list((scratch / "cache").glob("*.json"))) == 1, "cache was not persisted"
            print("PASS: real hpwnr crypt4 → fetch with HWID → raw/URI/sing-box → cache → rejected dummy refresh")
        finally:
            process.terminate()
            process.wait(timeout=10)
            provider.shutdown()
