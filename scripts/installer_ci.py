"""从矩阵 job 下载/生成的唯一目标发行包构建安装包，避免重复编译。"""

import argparse
from pathlib import Path

import installers


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--os", required=True, choices=("linux", "windows", "darwin"))
    parser.add_argument("--arch", required=True, choices=("amd64", "arm64"))
    parser.add_argument("--version", required=True)
    args = parser.parse_args()
    suffix = ".zip" if args.os == "windows" else ".tar.gz"
    candidates = list(Path("dist").glob(f"*_{args.os}_{args.arch}{suffix}"))
    if len(candidates) != 1:
        raise RuntimeError(f"应有一个目标发行包，实际为：{candidates}")
    installers.build(candidates[0], args.os, args.arch, args.version, Path("dist"))
