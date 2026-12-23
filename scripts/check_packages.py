"""Check provider package contents after authenticating the checksum file."""
import argparse
import hashlib
from pathlib import Path
from zipfile import BadZipFile, ZipFile

PROVIDER = "terraform-provider-mtncloud"
TARGETS = {
    "darwin": ("amd64", "arm64"),
    "freebsd": ("386", "amd64", "arm", "arm64"),
    "linux": ("386", "amd64", "arm", "arm64"),
    "windows": ("386", "amd64"),
}


def check_archive(path, executable):
    with ZipFile(path) as archive:
        binaries = [f for f in archive.infolist() if f.filename.startswith(PROVIDER)]
        if len(binaries) != 1 or binaries[0].filename != executable or not binaries[0].file_size:
            raise ValueError(f"missing, empty or unexpected provider binary: {path.name}")
        mode = binaries[0].external_attr >> 16
        if not executable.endswith(".exe") and not (mode & 0o111):
            raise ValueError(f"provider binary lacks execute permission: {path.name}")
        if archive.testzip() is not None:
            raise ValueError(f"corrupt ZIP member: {path.name}")


def check(directory, version):
    prefix = f"{PROVIDER}_{version}_"
    archives = {
        f"{prefix}{system}_{arch}.zip": f"{PROVIDER}_v{version}" + (".exe" if system == "windows" else "")
        for system, arches in TARGETS.items() for arch in arches
    }
    remaining = set(archives) | {prefix + "manifest.json"}
    for line in (directory / (prefix + "SHA256SUMS")).read_text().splitlines():
        digest, name = line.split()
        if name not in remaining:
            raise ValueError(f"unexpected or duplicate checksum entry: {name}")
        remaining.remove(name)
        path = directory / name
        if hashlib.sha256(path.read_bytes()).hexdigest() != digest:
            raise ValueError(f"checksum mismatch: {name}")
        if name in archives:
            check_archive(path, archives[name])
    if remaining:
        raise ValueError(f"missing checksum entries: {sorted(remaining)}")
    if {p.name for p in directory.glob("*.zip")} != set(archives):
        raise ValueError("unexpected ZIP archives in release directory")
    print(f"Verified {len(archives)} provider archives and the manifest for {version}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("version", help="release version without the v prefix")
    args = parser.parse_args()
    try:
        check(args.directory, args.version)
    except (OSError, ValueError, BadZipFile) as exc:
        parser.error(str(exc))
