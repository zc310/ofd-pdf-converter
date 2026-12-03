"""校验安装布局、版本转换、卸载保护和 App 元数据；不安装到系统。"""

from pathlib import Path
import json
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


def macos_tools(failure=None):
    """模拟 MyGo 输出及 macOS 校验工具，不在单元测试中编译或挂载镜像。"""
    app = None

    def run(command, **kwargs):
        nonlocal app
        if command[1] == "run":
            if failure == "build":
                raise subprocess.CalledProcessError(1, command)
            project = Path(command[-1])
            config = json.loads((project / "mygo.json").read_text())
            arch = command[command.index("-platform") + 1].split("/")[1]
            built = Path(command[command.index("-o") + 1]) / f"darwin-{arch}"
            app = built / installers.BUNDLE
            contents = app / "Contents"
            executable = contents / "MacOS" / config["name"]
            executable.parent.mkdir(parents=True)
            executable.write_bytes(b"MyGo executable")
            executable.chmod(0o755)
            shutil.copytree(project / "resources", contents / "Resources")
            (contents / "Resources/AppIcon.icns").write_bytes(b"icns")
            (contents / "Info.plist").write_bytes(plistlib.dumps({
                **config["macos"]["infoPlist"], "CFBundleExecutable": config["name"],
                "LSMinimumSystemVersion": config["macos"]["minimumSystemVersion"],
            }))
            signature = contents / "_CodeSignature"
            signature.mkdir()
            (signature / "CodeResources").write_bytes(b"MyGo signature")
            (built / f'{installers.APP}-{config["version"]}-{arch}.dmg').write_bytes(b"MyGo DMG")
        elif command[:2] == ["hdiutil", "attach"]:
            mount = Path(command[command.index("-mountpoint") + 1])
            shutil.copytree(app, mount / installers.BUNDLE)
            (mount / "Applications").symlink_to("/Applications")
        elif command[:2] == ["codesign", "--verify"]:
            if failure == "mounted-signature" and Path(command[-1]).parent.name == "mounted":
                raise subprocess.CalledProcessError(1, command)
        return subprocess.CompletedProcess(command, 0)

    return run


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

    def test_macos_mygo_build_keeps_versions_icons_legal_files_and_verifies_mounted_dmg(self):
        for arch, native in installers.MACOS_ARCH.items():
            with self.subTest(arch=arch), tempfile.TemporaryDirectory() as work:
                root = Path(work)
                source = payload(root / "payload", "darwin", arch)
                (source / "BUILD-INFO.txt").write_text(
                    f"release: v1.2.3-rc.1\ntarget: darwin/{arch}\nsource_commit: revision\n",
                    encoding="utf-8")
                output = root / "converter.dmg"
                with patch("installers.os.uname") as uname, \
                     patch("installers.shutil.which", return_value="/compiler/go"), \
                     patch("installers.subprocess.check_output", return_value="revision\n"), \
                     patch("installers.subprocess.run", side_effect=macos_tools()) as run:
                    uname.return_value.sysname = "Darwin"
                    installers.build_dmg(source, output, "v1.2.3-rc.1", arch, root)
                self.assertEqual(output.read_bytes(), b"MyGo DMG")
                config = json.loads((root / "mygo/mygo.json").read_text())
                self.assertEqual(config["main"], str(installers.ROOT))
                self.assertEqual(config["version"], "1.2.3-rc.1")
                self.assertEqual(config["identifier"], "com.github.zc310.ofd-pdf-converter")
                self.assertEqual(config["macos"]["icon"], str(installers.ROOT / "assets/icon.icns"))
                app = root / "mygo/built" / f"darwin-{arch}" / installers.BUNDLE
                info = plistlib.loads((app / "Contents/Info.plist").read_bytes())
                self.assertEqual(info["CFBundleExecutable"], "OFD PDF Converter")
                self.assertEqual(info["LSArchitecturePriority"], [native])
                self.assertEqual(info["LSMinimumSystemVersion"], "13.0")
                self.assertEqual(info["CFBundleShortVersionString"], "1.2.3")
                self.assertEqual(info["CFBundleVersion"], "1.2.3")
                self.assertTrue((app / "Contents/MacOS/OFD PDF Converter").stat().st_mode & 0o111)
                self.assertEqual((app / "Contents/_CodeSignature/CodeResources").read_bytes(),
                                 b"MyGo signature")
                distribution = app / "Contents/Resources/Distribution"
                self.assertEqual((distribution / "LICENSES/example").read_text(), "license")
                self.assertFalse((distribution / installers.APP).exists())
                self.assertTrue((distribution / "安装说明.txt").is_file())
                commands = [call.args[0] for call in run.call_args_list]
                build_call = next(call for call in run.call_args_list if call.args[0][1] == "run")
                command = build_call.args[0]
                mygo_version = next(line.split()[1] for line in
                                    (installers.ROOT / "go.mod").read_text().splitlines()
                                    if line.strip().startswith("github.com/egoist/mygo "))
                self.assertEqual(command[:8], [
                    "/compiler/go", "run", f"github.com/egoist/mygo/cmd/mygo@{mygo_version}",
                    "build", "-platform", f"darwin/{arch}", "-sign", "-",
                ])
                env = build_call.kwargs["env"]
                self.assertEqual(env["GOWORK"], str(root / "mygo/go.work"))
                self.assertEqual(env["GOTOOLCHAIN"], "local")
                self.assertEqual(env["CGO_ENABLED"], "0")
                self.assertEqual(env["MYGO_LDFLAGS"],
                                 "-X github.com/zc310/ofd-pdf-converter/internal/ui.Version=v1.2.3-rc.1")
                self.assertFalse(any(c[:2] == ["hdiutil", "create"] for c in commands))
                checks = [c for c in commands if c[0] == "lipo"]
                self.assertEqual(len(checks), 2)
                self.assertTrue(all(c[2:] == ["-verify_arch", native] for c in checks))
                self.assertTrue(all(Path(c[1]).is_file() for c in checks))
                self.assertEqual(commands[-1][:2], ["hdiutil", "detach"])

    def test_macos_mygo_failure_preserves_existing_dmg_and_detaches_failed_mount(self):
        for failure in ("build", "mounted-signature"):
            with self.subTest(failure=failure), tempfile.TemporaryDirectory() as work:
                root = Path(work)
                source = payload(root / "payload", "darwin", "arm64")
                with (source / "BUILD-INFO.txt").open("a") as out:
                    out.write("source_commit: revision\n")
                output = root / "converter.dmg"
                output.write_bytes(b"previous DMG")
                with patch("installers.os.uname") as uname, \
                     patch("installers.shutil.which", return_value="/compiler/go"), \
                     patch("installers.subprocess.check_output", return_value="revision\n"), \
                     patch("installers.subprocess.run", side_effect=macos_tools(failure)) as run:
                    uname.return_value.sysname = "Darwin"
                    with self.assertRaises(subprocess.CalledProcessError):
                        installers.build_dmg(source, output, "v0.1.0", "arm64", root)
                self.assertEqual(output.read_bytes(), b"previous DMG")
                if failure == "mounted-signature":
                    self.assertEqual(run.call_args.args[0][:2], ["hdiutil", "detach"])

    def test_macos_mygo_rejects_archive_from_other_version_or_source_commit(self):
        for version, revision in (("v9.0.0", "revision"), ("v0.1.0", "other")):
            with self.subTest(version=version, revision=revision), tempfile.TemporaryDirectory() as work:
                root = Path(work)
                source = payload(root / "payload", "darwin", "arm64")
                with (source / "BUILD-INFO.txt").open("a") as out:
                    out.write("source_commit: revision\n")
                with patch("installers.os.uname") as uname, \
                     patch("installers.subprocess.check_output", return_value=revision + "\n"), \
                     patch("installers.subprocess.run") as run:
                    uname.return_value.sysname = "Darwin"
                    with self.assertRaisesRegex(ValueError, "相同提交"):
                        installers.build_dmg(source, root / "out.dmg", version, "arm64", root)
                run.assert_not_called()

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
