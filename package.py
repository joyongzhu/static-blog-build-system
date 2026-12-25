"""Build the win-x64 portable archive and standalone executable, including the pinned Hugo release."""
from hashlib import sha256
from pathlib import Path
from tempfile import TemporaryDirectory
from urllib.request import urlopen
from zipfile import ZipFile, ZIP_DEFLATED
import json
import shutil
import subprocess
import sys
from xml.etree import ElementTree

ROOT = Path(__file__).resolve().parent
OUT = ROOT / "artifacts"
VERSION = ElementTree.parse(ROOT / "Directory.Build.props").findtext(".//Version")
HUGO = "hugo_extended_0.147.9_windows-amd64.zip"
DIGEST = "48021619f3e857bdee30fdc5ea3ce139fd6da1ddb0c70e5efb371a556b171f2a"


def add_hugo(folder, archive):
    if sha256(archive.read_bytes()).hexdigest() != DIGEST:
        raise ValueError("Hugo SHA256 mismatch")
    with ZipFile(archive) as bundle:
        for source, target in [("hugo.exe", "hugo.exe"), ("LICENSE", "notices/Hugo.txt"),
                               ("README.md", "notices/Hugo.md")]:
            (folder / target).write_bytes(bundle.read(source))


def add_notices(folder):
    assets = json.loads((ROOT / "Desktop/obj/project.assets.json").read_text(encoding="utf-8-sig"))
    runtime = json.loads((folder / "SBBS.runtimeconfig.json").read_text(encoding="utf-8-sig"))
    for framework in runtime["runtimeOptions"]["includedFrameworks"]:
        name = framework["name"]
        pack = name.lower() + ".runtime.win-x64"
        candidates = (Path(root) / pack / framework["version"] for root in assets["packageFolders"])
        location = next(path for path in candidates if path.exists())
        for file in location.iterdir():
            if file.name.lower().startswith(("license", "third-party-notices")):
                shutil.copyfile(file, folder / "notices" / (name + "-" + file.name))


def package():
    OUT.mkdir(exist_ok=True)
    with TemporaryDirectory(dir=OUT) as temp:
        folder = Path(temp) / "SBBS"
        subprocess.run(["dotnet", "publish", "Desktop", "-c", "Release", "-r", "win-x64",
                        "--self-contained", "-o", str(folder)], check=True, cwd=ROOT)
        for name in ("sample", "notices"):
            shutil.copytree(ROOT / name, folder / name)
        shutil.copyfile(ROOT / "README.md", folder / "README.txt")
        add_notices(folder)
        if len(sys.argv) > 1:
            archive = Path(sys.argv[1])
        else:
            archive = Path(temp) / HUGO
            with urlopen("https://github.com/gohugoio/hugo/releases/download/v0.147.9/" + HUGO,
                         timeout=120) as response, archive.open("wb") as dest:
                shutil.copyfileobj(response, dest)
        add_hugo(folder, archive)
        result = OUT / f"SBBS-{VERSION}-win-x64.zip"
        with ZipFile(result, "w", compression=ZIP_DEFLATED) as bundle:
            for file in sorted(folder.rglob("*")):
                if file.is_file() and file.suffix != ".pdb":
                    bundle.write(file, file.relative_to(folder.parent))
        with ZipFile(result) as bundle:
            if bundle.testzip() or any(bundle.read("SBBS/" + exe)[:2] != b"MZ"
                                       for exe in ("SBBS.exe", "hugo.exe")):
                raise ValueError("Invalid package")
        standalone = Path(temp) / "single"
        subprocess.run(["dotnet", "publish", "Desktop", "-c", "Release", "-r", "win-x64",
                        "--self-contained", "-p:PublishSingleFile=true",
                        "-p:IncludeAllContentForSelfExtract=true", "-p:EnableCompressionInSingleFile=true",
                        f"-p:BundleAssets={folder}", "-o", str(standalone)], check=True, cwd=ROOT)
        exe = result.with_suffix(".exe")
        shutil.copyfile(standalone / "SBBS.exe", exe)
        if b"hugo.exe" not in exe.read_bytes():
            raise ValueError("Missing Hugo in standalone package")
        hashes = "".join(f"{sha256(f.read_bytes()).hexdigest()}  {f.name}\n" for f in (result, exe))
        (OUT / "SHA256SUMS.txt").write_text(hashes, encoding="ascii", newline="\n")
        print(hashes)


if __name__ == "__main__":
    package()
