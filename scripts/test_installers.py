"""校验安装布局、版本转换、卸载保护和 App 元数据；不安装到系统。"""

from pathlib import Path
import plistlib
import shutil
import struct
import subprocess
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

    def test_linux_tree_keeps_dependencies_icons_and_desktop_entry(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            source = payload(root / "payload")
            tree = root / "tree"
            installers.linux_tree(source, tree)
            self.assertEqual((tree / "usr/bin/ofd-pdf-converter").readlink(), Path("/opt/ofd-pdf-converter/ofd-pdf-converter"))
            self.assertEqual((tree / "opt/ofd-pdf-converter/ofd-pdf-converter").stat().st_mode & 0o111, 0o111)
            self.assertTrue((tree / "opt/ofd-pdf-converter/LICENSES/example").is_file())
            desktop = (tree / "usr/share/applications/ofd-pdf-converter.desktop").read_text()
            self.assertIn("Exec=ofd-pdf-converter %F", desktop)
            self.assertIn("Icon=ofd-pdf-converter", desktop)
            self.assertIn("Terminal=false", desktop)
            self.assertTrue((tree / "usr/share/icons/hicolor/scalable/apps/ofd-pdf-converter.svg").is_file())

    @unittest.skipUnless(shutil.which("dpkg-deb"), "环境没有 dpkg-deb")
    def test_deb_architecture_dependencies_and_payload(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            tree = root / "tree"
            installers.linux_tree(payload(root / "payload"), tree)
            output = root / "converter.deb"
            installers.build_deb(tree, output, "v0.2.0-beta.1", "arm64")
            info = subprocess.check_output(["dpkg-deb", "-f", str(output)], text=True)
            self.assertIn("Architecture: arm64", info)
            self.assertIn("Version: 0.2.0~beta.1", info)
            self.assertIn("libgl1", info)
            self.assertIn("libgtk-3-0", info)
            self.assertIn("zenity", info)
            self.assertNotIn("webkit", info)
            self.assertIn("shared-mime-info", info)
            for name in ("postinst", "postrm"):
                script = (tree / "DEBIAN" / name).read_text()
                self.assertIn("update-mime-database", script)
                self.assertIn("gtk-update-icon-cache", script)
                subprocess.run(["sh", "-n", str(tree / "DEBIAN" / name)], check=True)
            extracted = root / "extracted"
            subprocess.run(["dpkg-deb", "-x", str(output), str(extracted)], check=True)
            self.assertTrue((extracted / "opt/ofd-pdf-converter/LICENSES/example").is_file())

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
