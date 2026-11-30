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
URL = "https://github.com/zc310/ofd-pdf-converter"
LINUX_REFRESH = """if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database -q /usr/share/applications || :
fi
if command -v update-mime-database >/dev/null 2>&1; then
  update-mime-database /usr/share/mime >/dev/null 2>&1 || :
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || :
fi
"""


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


def linux_tree(payload, tree):
    shutil.copytree(payload, tree / "opt" / APP)
    (tree / "opt" / APP / APP).chmod(0o755)
    binary = tree / "usr/bin" / APP
    binary.parent.mkdir(parents=True)
    binary.symlink_to(f"/opt/{APP}/{APP}")
    for source, dest in (
        (ROOT / "packaging/linux/ofd-pdf-converter.desktop", f"usr/share/applications/{APP}.desktop"),
        (ROOT / "packaging/linux/ofd.xml", f"usr/share/mime/packages/{APP}.xml"),
        (ROOT / "assets/icon.svg", f"usr/share/icons/hicolor/scalable/apps/{APP}.svg"),
        (ROOT / "assets/icon.png", f"usr/share/icons/hicolor/256x256/apps/{APP}.png"),
        (ROOT / "LICENSE", f"usr/share/doc/{APP}/copyright"),
    ):
        target = tree / dest
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, target)


def build_deb(tree, output, version, arch):
    deb_version, _, _ = versions(version)
    control = tree / "DEBIAN/control"
    control.parent.mkdir()
    installed_size = sum(p.stat().st_size for p in tree.rglob("*") if p.is_file() and not p.is_symlink()) // 1024
    control.write_text(
        f"Package: {APP}\nVersion: {deb_version}\nArchitecture: {arch}\n"
        f"Maintainer: zc310 <93672020@qq.com>\nSection: utils\nPriority: optional\n"
        f"Installed-Size: {installed_size}\nHomepage: {URL}\n"
        "Depends: libc6, libgtk-3-0, libgl1, zenity, xdg-utils, shared-mime-info\n"
        "Recommends: fonts-noto-cjk\n"
        "Description: Native OFD and PDF document converter\n"
        " Convert OFD and PDF locally, with streaming directory processing.\n",
        encoding="utf-8")
    for name in ("postinst", "postrm"):
        script = control.parent / name
        script.write_text("#!/bin/sh\nset -e\n" + LINUX_REFRESH + "exit 0\n", encoding="utf-8")
        script.chmod(0o755)
    subprocess.run(["dpkg-deb", "--root-owner-group", "--build", str(tree), str(output)], check=True)
    subprocess.run(["dpkg-deb", "--info", str(output)], check=True)


def build_rpm(tree, work, output, version, arch):
    _, rpm_version, rpm_release = versions(version)
    top = work / "rpm"
    for name in ("BUILD", "BUILDROOT", "RPMS", "SOURCES", "SPECS", "SRPMS"):
        (top / name).mkdir(parents=True)
    with tarfile.open(top / "SOURCES/payload.tar.gz", "w:gz") as archive:
        for path in sorted(tree.iterdir()):
            archive.add(path, arcname=path.name)
    spec = top / "SPECS/app.spec"
    spec.write_text(
        f"Name: {APP}\nVersion: {rpm_version}\nRelease: {rpm_release}\n"
        "Summary: Native OFD and PDF document converter\n"
        f"URL: {URL}\nLicense: Apache-2.0 AND LicenseRef-bundled\n"
        "Source0: payload.tar.gz\nAutoReqProv: no\n"
        "Requires: glibc, gtk3, libGL, zenity, xdg-utils, shared-mime-info\n"
        "%description\nLocal OFD/PDF conversion with streaming directory processing.\n"
        "%prep\n%setup -q -c\n"
        '%install\nmkdir -p "%{buildroot}"\ncp -a . "%{buildroot}/"\n'
        "%files\n/opt/ofd-pdf-converter\n/usr/bin/ofd-pdf-converter\n"
        "/usr/share/applications/ofd-pdf-converter.desktop\n"
        "/usr/share/mime/packages/ofd-pdf-converter.xml\n"
        "/usr/share/icons/hicolor/scalable/apps/ofd-pdf-converter.svg\n"
        "/usr/share/icons/hicolor/256x256/apps/ofd-pdf-converter.png\n"
        "/usr/share/doc/ofd-pdf-converter\n"
        "%post\n" + LINUX_REFRESH +
        "%postun\n" + LINUX_REFRESH,
        encoding="utf-8")
    target = {"amd64": "x86_64", "arm64": "aarch64"}[arch]
    subprocess.run(["rpmbuild", "-bb", str(spec), "--target", target,
                    "--define", f"_topdir {top}", "--define", "__os_install_post %{nil}",
                    "--define", "__debug_install_post %{nil}", "--define", "debug_package %{nil}",
                    "--define", f"_dbpath {top / 'db'}", "--define", f"_tmppath {work}",
                    "--define", "_build_id_links none", "--define", "_binary_payload w9.gzdio"], check=True)
    packages = list((top / "RPMS").rglob("*.rpm"))
    if len(packages) != 1:
        raise RuntimeError("RPM 构建未生成唯一的发行包")
    shutil.copyfile(packages[0], output)
    subprocess.run(["rpm", "--dbpath", str(top / "db"), "-qip", str(output)], check=True)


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
        tree = work / "linux-root"
        if system == "linux":
            linux_tree(payload, tree)
        for fmt in formats:
            suffix = "-setup.exe" if fmt == "exe" else "." + fmt
            target = output / f"{APP}_{label}_{system}_{arch}{suffix}"
            if fmt == "deb":
                build_deb(tree, target, version, arch)
            elif fmt == "rpm":
                # DEBIAN 元数据只用于 DEB，不进入 RPM。
                if (tree / "DEBIAN").exists():
                    shutil.rmtree(tree / "DEBIAN")
                build_rpm(tree, work, target, version, arch)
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
