"""Build native release archives and checksums locally."""

import argparse
from datetime import datetime, timezone
import gzip
import hashlib
import io
import os
from pathlib import Path
import re
import stat
import subprocess
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
RELEASE_FILES = ("LICENSE", "THIRD_PARTY_NOTICES")
ZIP_EPOCH = 315532800  # ZIP dates start in 1980.


def pack_binary(archive: Path, binary: Path, release_files: list[Path], timestamp: int) -> None:
    entries = [(binary, 0o755), *((path, 0o644) for path in release_files)]
    if archive.suffix == ".zip":
        date = datetime.fromtimestamp(max(timestamp, ZIP_EPOCH), timezone.utc).timetuple()[:6]
        with zipfile.ZipFile(archive, "w") as target:
            for path, mode in entries:
                info = zipfile.ZipInfo(path.name, date)
                info.create_system = 3
                info.external_attr = (stat.S_IFREG | mode) << 16
                target.writestr(info, path.read_bytes(), compress_type=zipfile.ZIP_DEFLATED)
    else:
        with (
            archive.open("wb") as file,
            gzip.GzipFile(filename="", mode="wb", fileobj=file, mtime=timestamp) as compressed,
            tarfile.open(fileobj=compressed, mode="w") as target,
        ):
            for path, mode in entries:
                data = path.read_bytes()
                info = tarfile.TarInfo(path.name)
                info.mode = mode
                info.size = len(data)
                info.mtime = timestamp
                target.addfile(info, io.BytesIO(data))


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True)
    parser.add_argument("--output", type=Path, default=ROOT / "dist")
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-[a-zA-Z0-9.-]+)?", args.version):
        parser.error("version must be a semantic version")
    timestamp = int(os.environ.get("SOURCE_DATE_EPOCH", ZIP_EPOCH))
    release_files = [ROOT / name for name in RELEASE_FILES if (ROOT / name).is_file()]
    if release_files and len(release_files) != len(RELEASE_FILES):
        parser.error("the public release requires LICENSE and THIRD_PARTY_NOTICES")
    installers = [ROOT / "scripts" / name for name in ("install.ps1", "install.sh")] if release_files else []
    if any(not installer.is_file() for installer in installers):
        parser.error("the public release requires both installer scripts")
    args.output.mkdir(parents=True, exist_ok=True)
    checksums = []
    for system in ("windows", "darwin", "linux"):
        for architecture in ("amd64", "arm64"):
            with tempfile.TemporaryDirectory(prefix="tradebird-cli-") as temporary:
                binary = Path(temporary) / ("tradebird.exe" if system == "windows" else "tradebird")
                environment = dict(os.environ, GOOS=system, GOARCH=architecture, CGO_ENABLED="0")
                subprocess.run(
                    ["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags",
                     f"-s -w -X main.version={args.version}", "-o", str(binary), "./cmd/tradebird"],
                    cwd=ROOT, env=environment, check=True,
                )
                suffix = ".zip" if system == "windows" else ".tar.gz"
                archive = args.output / f"tradebird_{args.version}_{system}_{architecture}{suffix}"
                pack_binary(archive, binary, release_files, timestamp)
                checksums.append(f"{hashlib.sha256(archive.read_bytes()).hexdigest()}  {archive.name}")
    for installer in installers:
        asset = args.output / installer.name
        asset.write_text(installer.read_text(encoding="utf-8"), encoding="utf-8", newline="\n")
        checksums.append(f"{hashlib.sha256(asset.read_bytes()).hexdigest()}  {asset.name}")
    (args.output / "SHA256SUMS").write_text("\n".join(checksums) + "\n", encoding="utf-8", newline="\n")
    print(f"Built six release archives and {len(installers)} installers in {args.output}")


if __name__ == "__main__":
    main()
