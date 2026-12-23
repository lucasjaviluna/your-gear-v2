"""Verify and exercise the native release package in an isolated temporary directory."""
import hashlib
import pathlib
import subprocess
import sys
import tarfile
import tempfile
import zipfile

root = pathlib.Path(sys.argv[1])
platform = sys.argv[2]
extension = ".zip" if platform.startswith("windows_") else ".tar.gz"
candidates = list(root.glob("*_" + platform + extension))
if len(candidates) != 1:
    raise SystemExit("expected exactly one package for " + platform)
package = candidates[0]
expected = {}
for line in (root / "checksums.txt").read_text(encoding="utf-8").splitlines():
    digest, name = line.split(maxsplit=1)
    expected[name.strip().lstrip("*")] = digest
if hashlib.sha256(package.read_bytes()).hexdigest() != expected.get(package.name):
    raise SystemExit("package checksum mismatch")
name = "gear.exe" if platform.startswith("windows_") else "gear"
with tempfile.TemporaryDirectory() as tmp:
    target = pathlib.Path(tmp) / name
    if extension == ".zip":
        with zipfile.ZipFile(package) as archive:
            data = archive.read(name)
    else:
        with tarfile.open(package, "r:gz") as archive:
            entry = archive.getmember(name)
            if not entry.isfile():
                raise SystemExit("binary is not a regular file")
            data = archive.extractfile(entry).read()
    target.write_bytes(data)
    target.chmod(0o755)
    help_text = subprocess.run([str(target), "--help"], capture_output=True, text=True, check=True).stdout
    version = subprocess.run([str(target), "--version"], capture_output=True, text=True, check=True).stdout
    if "gear" not in help_text.lower() or "dev" in version or "gear version" not in version:
        raise SystemExit("unexpected CLI help or version")
    print(platform, version.strip())
