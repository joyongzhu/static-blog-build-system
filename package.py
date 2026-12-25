"""Build the Go + Wails Windows client after npm ci and npm run build in frontend/."""
from hashlib import sha256
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory
from urllib.request import urlopen
from zipfile import ZipFile, ZIP_DEFLATED

ROOT = Path(__file__).resolve().parent
OUT = ROOT / "artifacts"
VERSION = json.loads((ROOT / "frontend/package.json").read_text())["version"]
HUGO = "hugo_extended_0.173.1_windows-amd64.zip"
DIGEST = "27186436f9db67605bb156ff4de040152adc33baf2e524ba444e3f2933019121"


def package():
    OUT.mkdir(exist_ok=True)
    exe = OUT / f"SBBS-{VERSION}-win-x64.exe"
    portable = exe.with_suffix(".zip")
    archive = ROOT / "bundle" / HUGO
    existing = archive.exists()
    if not (ROOT / "frontend/dist/index.html").stat().st_size:
        raise ValueError("Build the Vue frontend first")
    with TemporaryDirectory(dir=OUT) as temp:
        if not existing:
            if len(sys.argv) > 1:
                src = Path(sys.argv[1])
            else:
                src = Path(temp) / HUGO
                with urlopen("https://github.com/gohugoio/hugo/releases/download/v0.173.1/" + HUGO,
                             timeout=120) as response, src.open("wb") as dest:
                    shutil.copyfileobj(response, dest)
        else:
            src = archive
        if sha256(src.read_bytes()).hexdigest() != DIGEST:
            raise ValueError("Hugo SHA256 mismatch")
        if not existing:
            shutil.copyfile(src, archive)
        try:
            subprocess.run(["go", "build", "-trimpath", "-tags", "desktop,production",
                            "-ldflags", "-s -w -H windowsgui", "-o", str(exe), "."],
                           check=True, cwd=ROOT, env=dict(os.environ, GOOS="windows",
                                                        GOARCH="amd64", CGO_ENABLED="0"))
            with ZipFile(portable, "w", compression=ZIP_DEFLATED) as bundle:
                bundle.write(exe, "SBBS/SBBS.exe")
                bundle.write(ROOT / "README.md", "SBBS/README.txt")
                for file in sorted((ROOT / "sample").rglob("*.md")):
                    bundle.write(file, "SBBS/" + file.relative_to(ROOT).as_posix())
                with ZipFile(archive) as hugo:
                    bundle.writestr("SBBS/notices/Hugo.txt", hugo.read("LICENSE"))
        finally:
            if not existing:
                archive.unlink()
    with ZipFile(portable) as bundle:
        if bundle.testzip() or bundle.read("SBBS/SBBS.exe") != exe.read_bytes():
            raise ValueError("Invalid package")
    hashes = "".join(f"{sha256(f.read_bytes()).hexdigest()}  {f.name}\n" for f in (portable, exe))
    (OUT / "SHA256SUMS.txt").write_text(hashes, encoding="ascii", newline="\n")
    print(hashes)


if __name__ == "__main__":
    package()
