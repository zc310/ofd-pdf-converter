"""将发行压缩包转为 DEB/RPM、NSIS EXE 或 macOS App + DMG。"""

import argparse
import os
from pathlib import Path
import plistlib
import re
import shutil
import subprocess
import tarfile
import tempfile
import zipfile


ROOT = Path(__file__).resolve().parents[1]
APP = "ofd-pdf-converter"
BUNDLE = "OFD PDF Converter.app"


def versions(tag):
    """包管理器版本使用数字主体，原 tag 始终保留在包内构建信息中。"""
    match = re.fullmatch(r"v?(\d+\.\d+\.\d+)(?:-([A-Za-z0-9.-]+))?(?:\+[A-Za-z0-9.-]+)?", tag)
    if match:
        base, pre = match.groups()
        return base + ("~" + pre if pre else ""), base, "0." + pre.replace("-", ".") if pre else "1"
    label = re.sub(r"[^A-Za-z0-9.]", ".", tag).strip(".") or "development"
    return "0.0.0~" + label, "0.0.0", "0." + label


def extract_payload(archive_path, destination, system, arch):
    """只解包带唯一顶层目录的发行包，不执行包内脚本。"""
    if archive_path.name.endswith(".zip"):
        with zipfile.ZipFile(archive_path) as archive:
            for item in archive.infolist():
                p = Path(item.filename)
                if p.is_absolute() or ".." in p.parts:
                    raise ValueError("发行包中含有越界路径")
            archive.extractall(destination)
    else:
        with tarfile.open(archive_path) as archive:
            archive.extractall(destination, filter="data")
    roots = list(destination.iterdir())
    if len(roots) != 1 or not roots[0].is_dir():
        raise ValueError("发行包必须包含唯一的顶层目录")
    payload = roots[0]
    info = (payload / "BUILD-INFO.txt").read_text(encoding="utf-8")
    if f"target: {system}/{arch}\n" not in info:
        raise ValueError("发行包目标架构与安装包不一致")
    for name in ("LICENSE", "NOTICE", "README.md", APP + (".exe" if system == "windows" else "")):
        if not (payload / name).is_file():
            raise ValueError(f"发行包缺少 {name}")
    return payload


def build_linux(payload, output, version, arch, fmt):
    """用 nFPM 打包，沿用已有版本规则，保证与先前发行包的升级顺序一致。"""
    deb_version, rpm_version, rpm_release = versions(version)
    (payload / APP).chmod(0o755)
    env = {
        **os.environ,
        "OFD_NFPM_ROOT": str(ROOT),
        "OFD_NFPM_PAYLOAD": str(payload.resolve()),
        "OFD_NFPM_ARCH": arch,
        "OFD_NFPM_VERSION": deb_version if fmt == "deb" else rpm_version,
        "OFD_NFPM_RELEASE": "" if fmt == "deb" else rpm_release,
    }
    subprocess.run([
        "nfpm", "package", "--config", str(ROOT / "packaging/linux/nfpm.yaml"),
        "--packager", fmt, "--target", str(output.resolve()),
    ], cwd=ROOT, env=env, check=True)


def nsis_escape(value):
    return str(value).replace("$", "$$").replace('"', '$\\"')


def build_windows(payload, output, version, arch, work):
    # 明确列出卸载内容，只删除应用文件，不删除用户另外放入的文档。
    lines = []
    for path in sorted(payload.rglob("*")):
        if path.is_file():
            relative = path.relative_to(payload).as_posix().replace("/", "\\")
            lines.append(f'Delete "$INSTDIR\\{nsis_escape(relative)}"')
    for path in sorted((p for p in payload.rglob("*") if p.is_dir()), key=lambda p: len(p.parts), reverse=True):
        relative = path.relative_to(payload).as_posix().replace("/", "\\")
        lines.append(f'RMDir "$INSTDIR\\{nsis_escape(relative)}"')
    uninstall = work / "uninstall-files.nsh"
    uninstall.write_text("\n".join(lines) + "\n", encoding="utf-8")
    subprocess.run([
        "makensis", "-V3", f"-DPAYLOAD={payload}", f"-DOUTPUT={output}",
        f"-DICON={ROOT / 'assets/icon.ico'}", f"-DARCH={arch}",
        f"-DVERSION={nsis_escape(version)}", f"-DUNINSTALL_FILES={uninstall}",
        str(ROOT / "packaging/windows/installer.nsi"),
    ], check=True)


def mac_app(payload, destination, version, arch):
    app = destination / BUNDLE
    contents = app / "Contents"
    (contents / "MacOS").mkdir(parents=True)
    resources = contents / "Resources"
    resources.mkdir()
    executable = contents / "MacOS" / APP
    shutil.copyfile(payload / APP, executable)
    executable.chmod(0o755)
    shutil.copyfile(ROOT / "assets/icon.icns", resources / "AppIcon.icns")
    shutil.copytree(payload, resources / "Distribution", ignore=shutil.ignore_patterns(APP))
    _, numeric, _ = versions(version)
    info = {
        "CFBundleName": "OFD PDF Converter", "CFBundleDisplayName": "OFD / PDF 转换器",
        "CFBundleIdentifier": "com.github.zc310.ofd-pdf-converter",
        "CFBundleExecutable": APP, "CFBundlePackageType": "APPL",
        "CFBundleIconFile": "AppIcon.icns", "CFBundleShortVersionString": numeric,
        "CFBundleVersion": numeric, "LSMinimumSystemVersion": "13.0",
        "NSHighResolutionCapable": True, "NSPrincipalClass": "NSApplication",
        "CFBundleSupportedPlatforms": ["MacOSX"],
        "LSArchitecturePriority": [{"amd64": "x86_64", "arm64": "arm64"}[arch]],
    }
    with (contents / "Info.plist").open("wb") as out:
        plistlib.dump(info, out)
    (contents / "PkgInfo").write_bytes(b"APPL????")
    return app


def build_dmg(payload, output, version, arch, work):
    if os.name != "posix" or os.uname().sysname != "Darwin":
        raise RuntimeError("DMG 签名和验证必须在 macOS 上运行")
    image = work / "image"
    image.mkdir()
    app = mac_app(payload, image, version, arch)
    subprocess.run(["codesign", "--force", "--sign", "-", str(app)], check=True)
    subprocess.run(["codesign", "--verify", "--strict", "--verbose=2", str(app)], check=True)
    subprocess.run(["plutil", "-lint", str(app / "Contents/Info.plist")], check=True)
    (image / "Applications").symlink_to("/Applications")
    (image / "安装说明.txt").write_text(
        "将 OFD PDF Converter.app 拖入 Applications 后启动。\n"
        "本包只有本地 ad-hoc 签名，未进行 Developer ID 签名或 Apple 公证。\n"
        "第三方许可与源码获取链接位于应用 Contents/Resources/Distribution。\n", encoding="utf-8")
    subprocess.run(["hdiutil", "create", "-volname", "OFD PDF Converter",
                    "-srcfolder", str(image), "-ov", "-format", "UDZO", str(output)], check=True)
    subprocess.run(["hdiutil", "verify", str(output)], check=True)
    mount = work / "mounted"
    mount.mkdir()
    subprocess.run(["hdiutil", "attach", "-readonly", "-nobrowse", "-mountpoint", str(mount), str(output)], check=True)
    try:
        installed = mount / BUNDLE
        subprocess.run(["codesign", "--verify", "--strict", str(installed)], check=True)
        if not (installed / "Contents/MacOS" / APP).is_file() or not (mount / "Applications").is_symlink():
            raise RuntimeError("DMG 缺少应用程序或 Applications 入口")
    finally:
        subprocess.run(["hdiutil", "detach", str(mount)], check=True)


def build(archive, system, arch, version, output, formats=None):
    output = output.resolve()
    output.mkdir(parents=True, exist_ok=True)
    default = {"linux": ["deb", "rpm"], "windows": ["exe"], "darwin": ["dmg"]}
    formats = formats or default[system]
    if set(formats) - set(default[system]):
        raise ValueError("安装包格式与目标平台不匹配")
    label = re.sub(r"[^A-Za-z0-9._-]", "-", version).strip(".-")
    if not label:
        raise ValueError("版本不能为空")
    with tempfile.TemporaryDirectory(prefix="ofd-installers-") as temp:
        work = Path(temp)
        extracted = work / "payload"
        extracted.mkdir()
        payload = extract_payload(archive, extracted, system, arch)
        for fmt in formats:
            suffix = "-setup.exe" if fmt == "exe" else "." + fmt
            target = output / f"{APP}_{label}_{system}_{arch}{suffix}"
            if system == "linux":
                build_linux(payload, target, version, arch, fmt)
            elif fmt == "exe":
                build_windows(payload, target, version, arch, work)
            else:
                build_dmg(payload, target, version, arch, work)
            print(target)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archive", type=Path, required=True)
    parser.add_argument("--os", choices=("linux", "windows", "darwin"), required=True)
    parser.add_argument("--arch", choices=("amd64", "arm64"), required=True)
    parser.add_argument("--version", required=True)
    parser.add_argument("--output", type=Path, default=ROOT / "dist")
    parser.add_argument("--format", action="append", choices=("deb", "rpm", "exe", "dmg"))
    args = parser.parse_args()
    build(args.archive, args.os, args.arch, args.version, args.output, args.format)
