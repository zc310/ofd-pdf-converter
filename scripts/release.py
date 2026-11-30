"""交叉编译并打包单个平台，依赖信息来自该目标实际引用的 Go 模块。"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import struct
import subprocess
import tarfile
import tempfile
import zipfile


ROOT = Path(__file__).resolve().parents[1]
APP = "ofd-pdf-converter"
TARGETS = {(system, arch) for system in ("linux", "windows", "darwin") for arch in ("amd64", "arm64")}
# 同包提供这些依赖的原始源码；其余依赖也记录精确版本和公开源码下载地址。
SOURCE_MODULES = {"github.com/benoitkugler/textprocessing", "github.com/srwiley/scanx"}
NOTICE_PREFIXES = ("license", "copying", "notice", "copyright", "patents", "third-party")
WINDOWS_RESOURCE_TOOL = "github.com/akavel/rsrc@v0.10.2"


def json_values(text):
    """解析 go list 连续输出的多个 JSON 对象。"""
    decoder = json.JSONDecoder()
    index = 0
    while index < len(text):
        if text[index].isspace():
            index += 1
            continue
        value, index = decoder.raw_decode(text, index)
        yield value


def go(*args, env):
    return subprocess.check_output([env["OFD_GO_BINARY"], *args], cwd=ROOT, env=env, text=True)


def build_environment(system, arch, go_binary):
    binary = shutil.which(str(go_binary))
    if not binary:
        raise FileNotFoundError(f"找不到 Go 编译器：{go_binary}")
    binary = str(Path(binary).resolve())
    env = {**os.environ, "GOOS": system, "GOARCH": arch, "CGO_ENABLED": "0",
           "GOWORK": "off", "GOFLAGS": "-mod=readonly", "GOTOOLCHAIN": "local",
           "OFD_GO_BINARY": binary}
    # 不继承其他安装留下的 GOROOT，使用明确选择的编译器自己的默认值。
    env.pop("GOROOT", None)
    return env


def module_escape(value):
    return "".join("!" + char.lower() if char.isupper() else char for char in value)


def generate_windows_resource(build_root, arch, env):
    """在构建临时目录生成资源；生成器在宿主平台运行，输出目标架构的 COFF 文件。"""
    host = json.loads(go("env", "-json", "GOHOSTOS", "GOHOSTARCH", env=env))
    tool_env = {**env, "GOOS": host["GOHOSTOS"], "GOARCH": host["GOHOSTARCH"]}
    resource = build_root / f"resource_windows_{arch}.syso"
    subprocess.run([
        env["OFD_GO_BINARY"], "run", WINDOWS_RESOURCE_TOOL,
        "-arch", arch, "-ico", str(ROOT / "assets/icon.ico"),
        "-manifest", str(ROOT / "packaging/windows/app.manifest"), "-o", str(resource),
    ], cwd=build_root, env=tool_env, check=True)
    return resource


def verify_legacy_pe(executable):
    """检查兼容工具链的 PE 系统版本标记，防止意外切回上游编译器。"""
    with executable.open("rb") as binary:
        header = binary.read(64)
        if len(header) != 64 or header[:2] != b"MZ":
            raise ValueError("Windows 构建产物不是有效 PE 文件")
        pe_offset = struct.unpack_from("<I", header, 0x3c)[0]
        binary.seek(pe_offset)
        pe = binary.read(24 + 70)
    if len(pe) < 94 or pe[:4] != b"PE\0\0":
        raise ValueError("Windows 构建产物缺少 PE 文件头")
    os_version = struct.unpack_from("<HH", pe, 24 + 40)
    subsystem_version = struct.unpack_from("<HH", pe, 24 + 48)
    if os_version != (6, 1) or subsystem_version != (6, 1):
        raise ValueError(f"兼容工具链的 PE 版本标记错误：OS={os_version}, subsystem={subsystem_version}")
    return {"pe_os_version": "6.1", "pe_subsystem_version": "6.1"}


def collect_notices(module_dir, destination, header_only=False):
    """包括嵌入字体、字符映射和内置源码副本各自的许可与 NOTICE。"""
    found = []
    for path in sorted(module_dir.rglob("*")):
        if path.is_file() and path.name.lower().startswith(NOTICE_PREFIXES):
            relative = path.relative_to(module_dir)
            target = destination / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(path, target)
            found.append(relative.as_posix())
    if not found and header_only:
        # scanx 的固定版本只有源文件头声明许可，模块归档中缺少其引用的 LICENSE。
        headers = []
        for path in sorted(module_dir.glob("*.go")):
            if path.name.endswith("_test.go"):
                continue
            header = path.read_text(encoding="utf-8").split("\npackage ", 1)[0]
            if re.search(r"copyright|license", header, re.IGNORECASE):
                headers.append(f"--- {path.name} ---\n{header}\n")
        if headers:
            destination.mkdir(parents=True, exist_ok=True)
            (destination / "SOURCE-HEADERS.txt").write_text("\n".join(headers), encoding="utf-8")
            found.append("SOURCE-HEADERS.txt")
    if not found:
        raise RuntimeError(f"未找到模块的许可证或归属文件：{module_dir}")
    return found


def archive_package(stage, destination, windows):
    destination.parent.mkdir(parents=True, exist_ok=True)
    if windows:
        with zipfile.ZipFile(destination, "w", compression=zipfile.ZIP_DEFLATED) as archive:
            for path in sorted(stage.rglob("*")):
                if path.is_file():
                    archive.write(path, (Path(stage.name) / path.relative_to(stage)).as_posix())
    else:
        with tarfile.open(destination, "w:gz") as archive:
            archive.add(stage, arcname=stage.name)


def package(system, arch, version, output, go_binary="go", with_installers=False):
    if (system, arch) not in TARGETS:
        raise ValueError("不支持的目标平台")
    # tag 只作为元数据和文件名使用，不拼接进 shell 命令。
    label = re.sub(r"[^A-Za-z0-9._-]", "-", version).strip(".-")
    if not label:
        raise ValueError("版本名不能为空")
    name = f"{APP}_{label}_{system}_{arch}"
    output = output.resolve()
    env = build_environment(system, arch, go_binary)
    with tempfile.TemporaryDirectory(prefix="ofd-release-") as work:
        stage = Path(work) / name
        stage.mkdir()
        executable = stage / (APP + (".exe" if system == "windows" else ""))
        flags = "-s -w" + (" -H=windowsgui" if system == "windows" else "")
        build_root = ROOT
        options = []
        if system == "windows":
            # 在构建副本加入应用图标和 manifest，普通 go run 不受影响。
            build_root = Path(work) / "build"
            build_root.mkdir()
            for filename in ("main.go", "go.mod", "go.sum"):
                shutil.copyfile(ROOT / filename, build_root / filename)
            for directory in ("internal", "assets"):
                shutil.copytree(ROOT / directory, build_root / directory)
            generate_windows_resource(build_root, arch, env)
        subprocess.run([env["OFD_GO_BINARY"], "build", "-trimpath", *options, "-ldflags", flags, "-o", str(executable), "."],
                       cwd=build_root, env=env, check=True)
        for filename in ("README.md", "LICENSE", "NOTICE", "go.mod", "go.sum"):
            shutil.copyfile(ROOT / filename, stage / filename)
        (stage / "assets").mkdir()
        for filename in ("icon.svg", "icon.png", "icon.ico", "icon.icns"):
            shutil.copyfile(ROOT / "assets" / filename, stage / "assets" / filename)
        packages = list(json_values(go("list", "-deps", "-json", ".", env=env)))
        modules = {}
        for pkg in packages:
            module = pkg.get("Module")
            if module and not module.get("Main"):
                if module.get("Replace"):
                    raise RuntimeError(f"发行构建不接受替换模块：{module['Path']}")
                modules[module["Path"]] = module
        manifest = []
        source_lines = [
            "# 源码与依赖",
            "",
            f"发行版本：{version}",
            "",
            "项目源码：https://github.com/zc310/ofd-pdf-converter",
            "本次 tag 的精确提交见 BUILD-INFO.txt；GitHub Release 同时提供项目源码下载。",
            "使用该源码、包内 go.mod/go.sum 与 scripts/release.py 可重新构建和链接修改后的依赖。",
            "库可通过 Go workspace 或 replace 替换；自定义重链接请直接运行 go build，",
            "发行打包脚本为保证来源可追溯，会拒绝 replace。",
            "",
            "SOURCES/ 随包附带 textprocessing 和 scanx 的精确版本原始源码 ZIP。",
            "scanx 此版本仅在 scan.go 文件头声明 FreeType License OR GPL-2.0-or-later；",
            "归档缺少该头引用的 LICENSE。包内保留原声明和原始源码，",
            "其引用的 FreeType 许可全文另从本程序使用的 golang/freetype 模块附入。",
            "每项依赖的公开源码下载地址及对应许可文本如下：",
            "",
        ]
        for path, module in sorted(modules.items()):
            version_id = module["Version"]
            key = f"{path}@{version_id}"
            notice_dir = stage / "LICENSES" / key
            files = collect_notices(Path(module["Dir"]), notice_dir,
                                    header_only=path == "github.com/srwiley/scanx")
            if path == "github.com/srwiley/scanx":
                freetype = modules["github.com/golang/freetype"]
                reference = notice_dir / "referenced-freetype-license"
                referenced_files = collect_notices(Path(freetype["Dir"]), reference)
                files.extend("referenced-freetype-license/" + name for name in referenced_files)
            source_url = f"https://proxy.golang.org/{module_escape(path)}/@v/{module_escape(version_id)}.zip"
            manifest.append({"module": path, "version": version_id, "source": source_url, "notices": files})
            source_lines.append(f"- `{key}`：[源码]({source_url})；许可文本：`LICENSES/{key}/`。")
            if path in SOURCE_MODULES:
                download = json.loads(go("mod", "download", "-json", f"{path}@{version_id}", env=env))
                target = stage / "SOURCES" / f"{path.rsplit('/', 1)[-1]}-{version_id}.zip"
                target.parent.mkdir(exist_ok=True)
                shutil.copyfile(download["Zip"], target)
        goroot = Path(go("env", "GOROOT", env=env).strip())
        toolchain = {
            "go_version": go("version", env=env).strip(),
            "selection": "explicit compiler; GOTOOLCHAIN=local",
            "cgo_enabled": False,
        }
        metadata = goroot / "OFD-TOOLCHAIN.json"
        if metadata.is_file():
            toolchain.update(json.loads(metadata.read_text(encoding="utf-8")))
            if system == "windows" and toolchain.get("name") == "thongtech/go-legacy-win7":
                toolchain.update(verify_legacy_pe(executable))
            source_lines.extend([
                "", "## 编译工具链", "",
                f"本包使用 {toolchain['name']} {toolchain['release']}。",
                f"工具链源码与补丁：{toolchain['source']}",
                f"工具链归档：{toolchain['archive']}",
                f"归档 SHA-256：`{toolchain['sha256']}`",
                "使用兼容工具链不等于完整程序已通过旧版 Windows 验证。",
            ])
        for filename in ("LICENSE", "PATENTS"):
            if (goroot / filename).is_file():
                target = stage / "LICENSES" / "Go" / filename
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(goroot / filename, target)
        (stage / "DEPENDENCIES.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
        (stage / "TOOLCHAIN.json").write_text(json.dumps(toolchain, indent=2) + "\n", encoding="utf-8")
        (stage / "SOURCES.md").write_text("\n".join(source_lines) + "\n", encoding="utf-8")
        build_info = (f"release: {version}\ntarget: {system}/{arch}\n"
                      + json.dumps(toolchain, ensure_ascii=False, indent=2) + "\n"
                      + go("version", "-m", str(executable), env=env))
        revision = subprocess.run(["git", "rev-parse", "HEAD"], cwd=ROOT, capture_output=True, text=True)
        if revision.returncode == 0:
            build_info += "source_commit: " + revision.stdout.strip() + "\n"
        (stage / "BUILD-INFO.txt").write_text(build_info, encoding="utf-8")
        suffix = ".zip" if system == "windows" else ".tar.gz"
        artifact = output / (name + suffix)
        archive_package(stage, artifact, system == "windows")
        with artifact.open("rb") as content:
            digest = hashlib.file_digest(content, "sha256").hexdigest()
        print(f"{digest}  {artifact.name}")
        if with_installers:
            import installers
            installers.build(artifact, system, arch, version, output)
        return artifact


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--os", required=True, choices=("linux", "windows", "darwin"))
    parser.add_argument("--arch", required=True, choices=("amd64", "arm64"))
    parser.add_argument("--version", required=True)
    parser.add_argument("--output", type=Path, default=ROOT / "dist")
    parser.add_argument("--go", default="go", help="使用的 Go 可执行文件，禁止自动切换工具链")
    parser.add_argument("--installers", action="store_true", help="同时生成平台安装包；需要对应打包工具")
    args = parser.parse_args()
    package(args.os, args.arch, args.version, args.output, args.go, args.installers)


if __name__ == "__main__":
    main()
