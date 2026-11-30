"""在独立目录安装固定版本的 Linux amd64 旧版 Windows 兼容 Go 工具链。"""

import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import subprocess
import tarfile
import tempfile
from urllib.request import urlopen


VERSION = "1.27.4-1"
URL = (
    f"https://github.com/thongtech/go-legacy-win7/releases/download/v{VERSION}/"
    f"go-legacy-win7-{VERSION}.linux_amd64.tar.gz"
)
# 发布页 https://github.com/thongtech/go-legacy-win7/releases/tag/v1.27.4-1
SHA256 = "ac19ede77803f1b7e1de6bd43fa01882c6b16e8efd06a78416392a08bca99bc2"
SOURCE = f"https://github.com/thongtech/go-legacy-win7/tree/v{VERSION}"


def install_archive(archive_path, destination, expected_sha256=SHA256):
    """先校验再解包；不覆盖已有目录，也不修改系统 Go 或用户环境。"""
    with archive_path.open("rb") as content:
        actual = hashlib.file_digest(content, "sha256").hexdigest()
    if actual != expected_sha256:
        raise ValueError(f"工具链 SHA-256 不匹配：期望 {expected_sha256}，实际 {actual}")
    if destination.exists():
        raise FileExistsError(f"安装目录已存在，请使用新的独立目录：{destination}")
    destination.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="legacy-go-", dir=destination.parent) as work:
        staging = Path(work)
        with tarfile.open(archive_path, "r:gz") as archive:
            members = archive.getmembers()
            for member in members:
                path = PurePosixPath(member.name)
                if not path.parts and member.isdir():
                    continue
                if path.is_absolute() or ".." in path.parts or not path.parts or path.parts[0] != "go-legacy-win7":
                    raise ValueError(f"工具链归档路径不符合预期：{member.name}")
            archive.extractall(staging, members=members, filter="data")
        root = staging / "go-legacy-win7"
        if not (root / "bin/go").is_file() or not (root / "VERSION").is_file():
            raise ValueError("工具链归档缺少 bin/go 或 VERSION")
        shutil.move(str(root), str(destination))
    return destination / "bin/go"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--destination", required=True, type=Path)
    parser.add_argument("--archive", type=Path, help="使用已下载的归档，仍然检查固定 SHA-256")
    parser.add_argument("--github-output", type=Path)
    args = parser.parse_args()
    destination = args.destination.resolve()
    if args.archive:
        binary = install_archive(args.archive, destination)
    else:
        destination.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(prefix="legacy-download-", dir=destination.parent) as work:
            archive = Path(work) / "toolchain.tar.gz"
            with urlopen(URL, timeout=120) as response, archive.open("wb") as content:
                shutil.copyfileobj(response, content)
            binary = install_archive(archive, destination)
    env = {**os.environ, "GOROOT": str(destination), "GOTOOLCHAIN": "local", "GOWORK": "off"}
    version = subprocess.check_output([str(binary), "version"], env=env, text=True).strip()
    if version != "go version go1.27.4 linux/amd64":
        raise ValueError(f"工具链版本不符合预期：{version}")
    metadata = {
        "name": "thongtech/go-legacy-win7",
        "release": f"v{VERSION}",
        "archive": URL,
        "sha256": SHA256,
        "source": SOURCE,
        "go_version": version,
    }
    (destination / "OFD-TOOLCHAIN.json").write_text(json.dumps(metadata, indent=2) + "\n", encoding="utf-8")
    print(f"{version}\nsource: {SOURCE}\ngo_binary: {binary}")
    if args.github_output:
        with args.github_output.open("a", encoding="utf-8") as output:
            output.write(f"go_binary={binary}\n")


if __name__ == "__main__":
    main()
