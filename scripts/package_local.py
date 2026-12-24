"""Build an evaluation ZIP for Linux amd64; never include a queue snapshot."""
import argparse
import hashlib
import os
from pathlib import Path
import re
import subprocess
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
VERSION = "0.1.0"


def package(destination):
    if destination.exists() or destination.is_symlink():
        raise FileExistsError("Destino ja existe.")
    env = {**os.environ, "GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "0",
           "GOAMD64": "v1", "GOFLAGS": "", "GOEXPERIMENT": "", "GOWORK": "off",
           "GOTOOLCHAIN": "local"}

    def go(*args):
        return subprocess.check_output(["go", *args], cwd=ROOT, env=env, text=True).strip()

    version = re.search(r"^go (\d+\.\d+\.\d+)$", (ROOT / "go.mod").read_text(), re.M).group(1)
    if go("env", "GOVERSION") != "go" + version:
        raise ValueError("Use a versao exata declarada no go.mod.")
    goroot = Path(go("env", "GOROOT")).resolve()
    if go("list", "-m") != "github.com/juniordev830/fila-atendimento":
        raise ValueError("Modulo inesperado.")
    if len(go("list", "-m", "all").splitlines()) != 1:
        raise ValueError("Dependencia externa: revise os avisos antes de empacotar.")
    files = {"VERSION.txt": (VERSION + "\n").encode(),
             "README.md": (ROOT / "docs/INSTALACAO-LOCAL.md").read_bytes(),
             "CHANGELOG.md": (ROOT / "CHANGELOG.md").read_bytes()}
    # Include Go's exact license/patents and notices for all linked dependency
    # package ancestors (including vendored standard-library components).
    for name in ("LICENSE", "PATENTS", "VERSION"):
        files["notices/go/" + name] = (goroot / name).read_bytes()
    dirs = go("list", "-deps", "-f", "{{if .Standard}}{{.Dir}}{{end}}", ".")
    for line in dirs.splitlines():
        if not line.strip():
            continue
        directory = Path(line).resolve()
        if goroot not in directory.parents:
            raise ValueError("Dependencia standard fora de GOROOT.")
        for parent in (directory, *directory.parents):
            if parent == goroot:
                break
            for entry in parent.iterdir():
                if entry.is_file() and re.fullmatch(r"(LICENSE|LICENCE|NOTICE|COPYING|PATENTS)([._-].*)?", entry.name, re.I):
                    files["notices/go/" + entry.relative_to(goroot).as_posix()] = entry.read_bytes()
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / "fila-atendimento"
        go("build", "-trimpath", "-buildvcs=false", "-o", str(binary), ".")
        files["fila-atendimento"] = binary.read_bytes()
        info = go("version", "-m", str(binary)).splitlines()
        # First line contains a transient absolute path. Preserve only version.
        files["BUILD.txt"] = ("go" + version + " linux/amd64 CGO_ENABLED=0 GOAMD64=v1\n"
                              + "\n".join(info[1:]) + "\n").encode()
    files["SHA256SUMS"] = "".join(
        f"{hashlib.sha256(data).hexdigest()}  {name}\n" for name, data in sorted(files.items())
    ).encode()
    fd, temp = tempfile.mkstemp(prefix=".fila-package-", dir=destination.parent)
    try:
        with os.fdopen(fd, "w+b") as stream:
            with zipfile.ZipFile(stream, "w", compression=zipfile.ZIP_STORED) as archive:
                for name, content in sorted(files.items()):
                    item = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
                    item.create_system = 3
                    item.external_attr = (0o100755 if name == "fila-atendimento" else 0o100644) << 16
                    archive.writestr(item, content)
            stream.flush()
            os.fsync(stream.fileno())
        os.link(temp, destination)
    finally:
        os.unlink(temp)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("destination", type=Path)
    args = parser.parse_args()
    try:
        package(args.destination)
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"Pacote nao criado: {error}\n")
