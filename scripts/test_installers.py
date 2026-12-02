"""校验安装布局、版本转换、卸载保护和 App 元数据；不安装到系统。"""

from pathlib import Path
import plistlib
import shutil
import struct
import subprocess
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import installers


def payload(root, system="linux", arch="amd64"):
    root.mkdir()
    for name in ("LICENSE", "NOTICE", "README.md"):
        (root / name).write_text(name, encoding="utf-8")
    executable = root / (installers.APP + (".exe" if system == "windows" else ""))
    executable.write_bytes(b"test executable")
    executable.chmod(0o755)
    (root / "BUILD-INFO.txt").write_text(f"release: v0.1.0\ntarget: {system}/{arch}\n", encoding="utf-8")
    (root / "LICENSES").mkdir()
    (root / "LICENSES/example").write_text("license", encoding="utf-8")
    return root


class InstallerTests(unittest.TestCase):
    def test_package_versions_keep_prereleases_before_stable(self):
        self.assertEqual(installers.versions("v1.2.3"), ("1.2.3", "1.2.3", "1"))
        self.assertEqual(installers.versions("v1.2.3-rc.1"), ("1.2.3~rc.1", "1.2.3", "0.rc.1"))
        self.assertEqual(installers.versions("ci-abc123"), ("0.0.0~ci.abc123", "0.0.0", "0.ci.abc123"))

    @unittest.skipUnless(shutil.which("nfpm") and shutil.which("dpkg-deb"), "环境没有 nfpm 或 dpkg-deb")
    def test_deb_architectures_versions_dependencies_and_payload(self):
        """读取实际安装包，检查版本、依赖、权限及嵌套许可证文件。"""
        for arch in ("amd64", "arm64"):
            for tag in ("v0.2.0", "v0.2.0-beta.1", "ci-abc123"):
                with self.subTest(arch=arch, tag=tag), tempfile.TemporaryDirectory() as work:
                    root = Path(work)
                    source = payload(root / "payload with spaces", arch=arch)
                    output = root / "converter.deb"
                    installers.build_linux(source, output, tag, arch, "deb")
                    info = subprocess.check_output(["dpkg-deb", "-f", str(output)], text=True)
                    self.assertIn(f"Architecture: {arch}\n", info)
                    self.assertIn(f"Version: {installers.versions(tag)[0]}\n", info)
                    for dependency in ("libc6", "libgl1", "libgtk-3-0", "zenity", "xdg-utils", "shared-mime-info"):
                        self.assertIn(dependency, info)
                    self.assertIn("Recommends: fonts-noto-cjk", info)
                    control = root / "control"
                    subprocess.run(["dpkg-deb", "-e", str(output), str(control)], check=True)
                    for name in ("postinst", "postrm"):
                        script = control / name
                        self.assertIn("update-mime-database", script.read_text())
                        self.assertIn("gtk-update-icon-cache", script.read_text())
                        self.assertIn("update-desktop-database", script.read_text())
                        self.assertTrue(script.stat().st_mode & 0o111)
                        subprocess.run(["sh", "-n", str(script)], check=True)
                    extracted = root / "extracted"
                    subprocess.run(["dpkg-deb", "-x", str(output), str(extracted)], check=True)
                    self.assertEqual((extracted / "usr/bin/ofd-pdf-converter").readlink(),
                                     Path("/opt/ofd-pdf-converter/ofd-pdf-converter"))
                    self.assertEqual((extracted / "opt/ofd-pdf-converter/ofd-pdf-converter").stat().st_mode & 0o777, 0o755)
                    for path in source.rglob("*"):
                        if path.is_file():
                            self.assertEqual((extracted / "opt/ofd-pdf-converter" / path.relative_to(source)).read_bytes(),
                                             path.read_bytes())
                    for relative in (
                        "usr/share/applications/ofd-pdf-converter.desktop",
                        "usr/share/mime/packages/ofd-pdf-converter.xml",
                        "usr/share/icons/hicolor/scalable/apps/ofd-pdf-converter.svg",
                        "usr/share/icons/hicolor/256x256/apps/ofd-pdf-converter.png",
                        "usr/share/doc/ofd-pdf-converter/copyright",
                    ):
                        self.assertEqual((extracted / relative).stat().st_mode & 0o777, 0o644)
                    desktop = (extracted / "usr/share/applications/ofd-pdf-converter.desktop").read_text()
                    self.assertIn("Exec=ofd-pdf-converter %F", desktop)
                    self.assertIn("Icon=ofd-pdf-converter", desktop)
                    self.assertIn("Terminal=false", desktop)
                    listing = subprocess.check_output(["dpkg-deb", "-c", str(output)], text=True)
                    self.assertTrue(all("root/root" in line for line in listing.splitlines()))

    @unittest.skipUnless(shutil.which("nfpm") and shutil.which("rpm"), "环境没有 nfpm 或 rpm")
    def test_rpm_architectures_versions_dependencies_and_owned_files(self):
        """确保 RPM 沿用旧版预发布 Release 规则，且不认领系统共享目录。"""
        for arch, rpm_arch in (("amd64", "x86_64"), ("arm64", "aarch64")):
            for tag in ("v0.2.0", "v0.2.0-beta.1", "ci-abc123"):
                with self.subTest(arch=arch, tag=tag), tempfile.TemporaryDirectory() as work:
                    root = Path(work)
                    source = payload(root / "payload with spaces", arch=arch)
                    output = root / "converter.rpm"
                    installers.build_linux(source, output, tag, arch, "rpm")
                    def query(*args):
                        return subprocess.check_output(["rpm", "--dbpath", str(root / "rpmdb"),
                                                        "-qp", *args, str(output)], text=True)
                    _, version, release = installers.versions(tag)
                    self.assertEqual(query("--qf", "%{ARCH} %{VERSION} %{RELEASE}"), f"{rpm_arch} {version} {release}")
                    requires = query("--requires")
                    for dependency in ("glibc", "gtk3", "libGL", "zenity", "xdg-utils", "shared-mime-info"):
                        self.assertIn(dependency, requires)
                    files = query("-l").splitlines()
                    for path in source.rglob("*"):
                        if path.is_file():
                            self.assertIn("/opt/ofd-pdf-converter/" + path.relative_to(source).as_posix(), files)
                    for shared in ("/opt", "/usr", "/usr/bin", "/usr/share", "/usr/share/applications",
                                   "/usr/share/mime", "/usr/share/icons", "/usr/share/icons/hicolor", "/usr/share/doc"):
                        self.assertNotIn(shared, files)
                    self.assertFalse(any("DEBIAN" in path for path in files))
                    dump = query("--qf", "[%{FILENAMES}\t%{FILEMODES:perms}\t%{FILEUSERNAME}\t%{FILEGROUPNAME}\t%{FILELINKTOS}\n]")
                    rows = {parts[0]: parts[1:] for line in dump.splitlines() if (parts := line.split("\t"))}
                    self.assertEqual(rows["/opt/ofd-pdf-converter/ofd-pdf-converter"][:3], ["-rwxr-xr-x", "root", "root"])
                    self.assertEqual(rows["/usr/bin/ofd-pdf-converter"][-1], "/opt/ofd-pdf-converter/ofd-pdf-converter")
                    for path in ("/usr/share/applications/ofd-pdf-converter.desktop",
                                 "/usr/share/mime/packages/ofd-pdf-converter.xml",
                                 "/usr/share/icons/hicolor/scalable/apps/ofd-pdf-converter.svg",
                                 "/usr/share/icons/hicolor/256x256/apps/ofd-pdf-converter.png",
                                 "/usr/share/doc/ofd-pdf-converter/copyright"):
                        self.assertEqual(rows[path][:3], ["-rw-r--r--", "root", "root"])
                    scripts = query("--scripts")
                    for command in ("update-desktop-database", "update-mime-database", "gtk-update-icon-cache"):
                        self.assertEqual(scripts.count(f"if command -v {command} "), 2)

    @unittest.skipUnless(shutil.which("nfpm") and shutil.which("dpkg-deb") and shutil.which("rpm"),
                         "环境没有 nfpm、dpkg-deb 或 rpm")
    def test_linux_archive_builds_both_formats_outside_repository(self):
        """从发行包调用公共打包入口；验证工作目录独立、产物命名和双格式共用载荷。"""
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            source = payload(root / "payload")
            archive = root / "release.tar.gz"
            with tarfile.open(archive, "w:gz") as out:
                out.add(source, arcname="release")
            # 使用子进程从仓库外运行，确保缓存脚本路径仍能正确解析。
            subprocess.run([
                "python3", "-B", str(installers.ROOT / "scripts/installers.py"),
                "--os", "linux", "--arch", "amd64", "--version", "v0.2.0-beta.1",
                "--archive", str(archive), "--output", str(root / "out"),
            ], cwd=root, check=True)
            self.assertEqual(sorted(path.name for path in (root / "out").iterdir()), [
                "ofd-pdf-converter_v0.2.0-beta.1_linux_amd64.deb",
                "ofd-pdf-converter_v0.2.0-beta.1_linux_amd64.rpm",
            ])

    def test_windows_uninstall_only_removes_manifest_files(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            source = payload(root / "payload", "windows")
            with patch("installers.subprocess.run") as run:
                installers.build_windows(source, root / "setup.exe", "v0.2.0", "arm64", root)
            script = (root / "uninstall-files.nsh").read_text()
            self.assertIn('Delete "$INSTDIR\\ofd-pdf-converter.exe"', script)
            self.assertIn('RMDir "$INSTDIR\\LICENSES"', script)
            self.assertNotIn("/r", script.lower())
            args = run.call_args.args[0]
            self.assertIn("-DARCH=arm64", args)
            self.assertEqual(args[0], "makensis")
            self.assertEqual(installers.nsis_escape('$"'), '$$$\\"')

    def test_macos_bundle_can_launch_and_contains_legal_files(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            source = payload(root / "payload", "darwin", "arm64")
            app = installers.mac_app(source, root / "image", "v1.2.3-rc.1", "arm64")
            with (app / "Contents/Info.plist").open("rb") as data:
                info = plistlib.load(data)
            self.assertEqual(info["CFBundleExecutable"], installers.APP)
            self.assertEqual(info["LSArchitecturePriority"], ["arm64"])
            self.assertEqual(info["LSMinimumSystemVersion"], "13.0")
            self.assertEqual(info["CFBundleShortVersionString"], "1.2.3")
            self.assertTrue((app / "Contents/MacOS/ofd-pdf-converter").stat().st_mode & 0o111)
            self.assertTrue((app / "Contents/Resources/AppIcon.icns").is_file())
            self.assertTrue((app / "Contents/Resources/Distribution/LICENSES/example").is_file())
            self.assertFalse((app / "Contents/Resources/Distribution/ofd-pdf-converter").exists())

    def test_wrong_architecture_or_zip_escape_is_rejected(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            source = payload(root / "payload", "windows", "amd64")
            archive = root / "package.zip"
            with zipfile.ZipFile(archive, "w") as out:
                for path in source.rglob("*"):
                    if path.is_file():
                        out.write(path, Path("package") / path.relative_to(source))
            destination = root / "unpacked"
            destination.mkdir()
            with self.assertRaisesRegex(ValueError, "架构"):
                installers.extract_payload(archive, destination, "windows", "arm64")
            with zipfile.ZipFile(archive, "w") as out:
                out.writestr("../escape.txt", "bad")
            with self.assertRaisesRegex(ValueError, "越界"):
                installers.extract_payload(archive, root / "other", "windows", "amd64")
            self.assertFalse((root / "escape.txt").exists())

    def test_generated_icons_match_platform_formats(self):
        assets = installers.ROOT / "assets"
        png = (assets / "icon.png").read_bytes()
        self.assertEqual(png[:8], b"\x89PNG\r\n\x1a\n")
        self.assertEqual(struct.unpack_from(">II", png, 16), (256, 256))
        ico = (assets / "icon.ico").read_bytes()
        self.assertEqual(struct.unpack_from("<HH", ico), (0, 1))
        icns = (assets / "icon.icns").read_bytes()
        self.assertEqual(icns[:4], b"icns")


if __name__ == "__main__":
    unittest.main()
