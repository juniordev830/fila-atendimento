"""Verify two evaluated packages and the actual extracted binary over loopback."""
import hashlib
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parents[1]


def main():
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        archives = [work / name for name in ("first.zip", "second.zip")]
        for archive in archives:
            subprocess.run([sys.executable, ROOT / "scripts/package_local.py", archive], check=True)
        assert archives[0].read_bytes() == archives[1].read_bytes()
        digest = hashlib.sha256(archives[0].read_bytes()).hexdigest()
        app = work / "app"
        with zipfile.ZipFile(archives[0]) as archive:
            assert archive.testzip() is None
            names = set(archive.namelist())
            assert {"fila-atendimento", "VERSION.txt", "BUILD.txt", "README.md", "CHANGELOG.md",
                    "SHA256SUMS", "notices/go/LICENSE", "notices/go/PATENTS", "notices/go/VERSION"} <= names
            assert all(n in {"fila-atendimento", "VERSION.txt", "BUILD.txt", "README.md", "CHANGELOG.md", "SHA256SUMS"}
                       or n.startswith("notices/go/") for n in names)
            archive.extractall(app)
        for line in (app / "SHA256SUMS").read_text().splitlines():
            expected, name = line.split("  ", 1)
            assert hashlib.sha256((app / name).read_bytes()).hexdigest() == expected
        failed = subprocess.run([sys.executable, ROOT / "scripts/package_local.py", archives[0]],
                                capture_output=True)
        assert failed.returncode and hashlib.sha256(archives[0].read_bytes()).hexdigest() == digest
        binary = app / "fila-atendimento"
        binary.chmod(0o700)
        contents = {p.relative_to(app): hashlib.sha256(p.read_bytes()).hexdigest()
                    for p in app.rglob("*") if p.is_file()}
        data = work / "data"
        data.mkdir(mode=0o700)
        snapshot = data / "fila.json"
        backup = data / "backup.json"
        token = secrets.token_hex(32)
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with socket.socket() as s:
            s.bind(("127.0.0.1", 0))
            port = s.getsockname()[1]
        base = f"http://127.0.0.1:{port}"
        env = {k: os.environ[k] for k in ("PATH", "LANG", "LC_ALL") if k in os.environ}
        env.update(ADDR=f"127.0.0.1:{port}", API_TOKEN=token, QUEUE_FILE=str(snapshot))

        def call(path, method="GET", payload=None, auth=True, extra_headers=None):
            headers = {"Authorization": "Bearer " + token} if auth else {}
            headers.update(extra_headers or {})
            if payload is not None:
                headers["Content-Type"] = "application/json"
            request = urllib.request.Request(base + path, method=method, headers=headers,
                                             data=None if payload is None else json.dumps(payload).encode())
            try:
                with opener.open(request, timeout=2) as response:
                    return response.status, response.read()
            except urllib.error.HTTPError as error:
                return error.code, error.read()

        def stop(proc):
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()

        def start(strict, path=snapshot, authenticated=True):
            proc = subprocess.Popen([binary], cwd=app, env={**env, "QUEUE_FILE": str(path),
                                    "API_TOKEN": token if authenticated else "",
                                    "QUEUE_REQUIRE_EXISTING": str(strict)},
                                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            try:
                for _ in range(60):
                    assert proc.poll() is None
                    try:
                        if call("/health", auth=False)[0] == 200:
                            assert proc.poll() is None
                            return proc
                    except OSError:
                        pass
                    time.sleep(.1)
                raise RuntimeError("Servidor local nao iniciou.")
            except BaseException:
                stop(proc)
                raise

        process = start(0)
        try:
            assert call("/tickets", auth=False)[0] == 401
            assert call("/tickets", "POST", auth=False)[0] == 401
            browser = {"Origin": "https://foreign.invalid", "Sec-Fetch-Site": "cross-site"}
            assert call("/tickets", "POST", extra_headers=browser)[0] == 403
            assert call("/tickets", "POST", auth=False, extra_headers=browser)[0] == 401
            assert json.loads(call("/tickets")[1]) == []
            assert call("/tickets", "POST")[0] == 201
            assert call("/tickets", "POST")[0] == 201
            assert call("/call", "POST", {"desk": "ficticio-1"})[0] == 200
            status, before = call("/tickets")
            assert call("/reports/summary.csv", auth=False)[0] == 401
            persisted = snapshot.read_bytes()
            assert call("/reports/summary.csv") == (200, b"status,count\nwaiting,1\ncalled,1\ncompleted,0\nabsent,0\ncancelled,0\n")
            assert call("/reports/summary.csv?desk=ficticio-1") == (200, b"status,count\nwaiting,0\ncalled,1\ncompleted,0\nabsent,0\ncancelled,0\n")
            assert call("/reports/summary.csv?desk=ficticio-1&desk=other")[0] == 400
            assert snapshot.read_bytes() == persisted
            assert status == 200
            exported, raw = call("/export")
            assert exported == 200
            with backup.open("xb") as file:
                file.write(raw)
            backup.chmod(0o600)
        finally:
            stop(process)
        saved = snapshot.read_bytes()
        subprocess.run([binary, "--check-snapshot", backup, "--against-current", snapshot], check=True)
        assert snapshot.read_bytes() == saved
        process = start(1)
        try:
            assert call("/tickets")[1] == before
            assert call("/resolve", "POST", {"id": 1, "status": "completed", "expected_desk": "ficticio-1"})[0] == 200
            assert json.loads(call("/tickets", "POST")[1])["id"] == 3
        finally:
            stop(process)
        assert snapshot.read_bytes() != saved
        restored = data / "restored.json"
        restored.write_bytes(backup.read_bytes())
        process = start(1, restored)
        try:
            assert call("/tickets")[1] == before
            assert json.loads(call("/tickets", "POST")[1])["id"] == 3
        finally:
            stop(process)
        assert backup.read_bytes() == raw
        # The token-free demo must reject cross-origin writes (and foreign Host
        # names even on a same-origin request) without consuming IDs or saving.
        local_snapshot = data / "local-demo.json"
        process = start(0, local_snapshot, authenticated=False)
        try:
            original = local_snapshot.read_bytes()
            assert call("/tickets", "POST", auth=False, extra_headers=browser)[0] == 403
            assert call("/tickets", "POST", auth=False, extra_headers={
                "Host": "foreign.invalid", "Origin": "http://foreign.invalid",
                "Sec-Fetch-Site": "same-origin",
            })[0] == 403
            assert local_snapshot.read_bytes() == original
            assert json.loads(call("/tickets", "POST", auth=False, extra_headers={
                "Origin": base, "Sec-Fetch-Site": "same-origin",
            })[1])["id"] == 1
            assert json.loads(call("/tickets", "POST", auth=False)[1])["id"] == 2
        finally:
            stop(process)
        # Check the real extracted command on synthetic aliases and a FIFO.
        alias = data / "alias.json"
        broken = data / "broken.json"
        fifo = data / "pipe.json"
        alias.symlink_to(backup)
        broken.symlink_to(data / "absent.json")
        os.mkfifo(fifo, 0o600)
        for special in (alias, broken, fifo):
            checked = subprocess.run([binary, "--check-snapshot", special], cwd=app,
                                     env=env, capture_output=True, timeout=5)
            assert checked.returncode != 0
        failed = subprocess.run([binary], cwd=app, env={**env, "QUEUE_FILE": str(broken),
                                "QUEUE_REQUIRE_EXISTING": "0"}, capture_output=True, timeout=5)
        assert failed.returncode and broken.is_symlink() and not broken.exists()
        assert alias.is_symlink() and backup.read_bytes() == raw
        missing = data / "missing.json"
        failed = subprocess.run([binary], cwd=app, env={**env, "QUEUE_FILE": str(missing),
                                "QUEUE_REQUIRE_EXISTING": "1"}, capture_output=True, timeout=5)
        assert failed.returncode and not missing.exists()
        assert contents == {p.relative_to(app): hashlib.sha256(p.read_bytes()).hexdigest()
                            for p in app.rglob("*") if p.is_file()}
        print(f"ZIP reproducivel: {archives[0].stat().st_size} bytes sha256={digest}; "
              "HTTP autenticacao, origem/Host, emissao, chamada, backup, restart, restore, sequencia e arquivos intactos.")


if __name__ == "__main__":
    main()
