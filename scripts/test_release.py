"""发行打包的归属收集和压缩包内容检查，不构建或下载依赖。"""

from pathlib import Path
import os
import struct
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import release


class ReleaseTests(unittest.TestCase):
    def test_multiple_go_json_values(self):
        self.assertEqual(list(release.json_values(' \n{"Path":"one"}\n{"Path":"two"}\n')),
                         [{"Path": "one"}, {"Path": "two"}])
        self.assertEqual(release.module_escape("github.com/ByteArena/pkg"), "github.com/!byte!arena/pkg")

    def test_compiler_selection_disables_automatic_toolchain_switch(self):
        with tempfile.TemporaryDirectory() as work:
            binary = Path(work) / "bin/go"
            binary.parent.mkdir()
            binary.write_text("compiler", encoding="utf-8")
            with patch.dict(os.environ, {"GOROOT": "/wrong/toolchain", "GOTOOLCHAIN": "auto"}):
                with patch("release.shutil.which", return_value=str(binary)):
                    env = release.build_environment("windows", "arm64", binary)
            self.assertEqual(env["OFD_GO_BINARY"], str(binary.resolve()))
            self.assertEqual(env["GOTOOLCHAIN"], "local")
            self.assertNotIn("GOROOT", env)
            self.assertEqual(env["CGO_ENABLED"], "0")
            self.assertEqual(env["GOARCH"], "arm64")
            self.assertEqual(env["GOWORK"], "off")

    def test_windows_resource_generator_runs_on_host_for_cross_build(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            env = {"OFD_GO_BINARY": "/compiler/go", "GOOS": "windows", "GOARCH": "arm64",
                   "CGO_ENABLED": "0", "GOTOOLCHAIN": "local"}
            with patch("release.go", return_value='{"GOHOSTOS":"linux","GOHOSTARCH":"amd64"}'):
                with patch("release.subprocess.run") as run:
                    resource = release.generate_windows_resource(root, "arm64", env)
            args = run.call_args.args[0]
            options = run.call_args.kwargs
            self.assertEqual(args[:3], ["/compiler/go", "run", release.WINDOWS_RESOURCE_TOOL])
            self.assertEqual(args[args.index("-arch") + 1], "arm64")
            self.assertEqual(Path(args[args.index("-o") + 1]), resource)
            self.assertEqual(resource.parent, root)
            self.assertEqual(options["env"]["GOOS"], "linux")
            self.assertEqual(options["env"]["GOARCH"], "amd64")
            self.assertEqual((env["GOOS"], env["GOARCH"]), ("windows", "arm64"))
            self.assertTrue(options["check"])

    def test_legacy_pe_version_is_checked(self):
        with tempfile.TemporaryDirectory() as work:
            binary = Path(work) / "app.exe"
            data = bytearray(512)
            data[:2] = b"MZ"
            struct.pack_into("<I", data, 0x3c, 128)
            data[128:132] = b"PE\0\0"
            struct.pack_into("<HH", data, 128 + 24 + 40, 6, 1)
            struct.pack_into("<HH", data, 128 + 24 + 48, 6, 1)
            binary.write_bytes(data)
            self.assertEqual(release.verify_legacy_pe(binary)["pe_os_version"], "6.1")
            struct.pack_into("<HH", data, 128 + 24 + 48, 10, 0)
            binary.write_bytes(data)
            with self.assertRaisesRegex(ValueError, "PE 版本"):
                release.verify_legacy_pe(binary)

    def test_nested_licenses_and_notices(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            module, target = root / "module", root / "notices"
            for name in ("LICENSE", "NOTICE", "internal/font/LICENSE.md", "data/COPYING.txt", "ignored.go"):
                path = module / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(name, encoding="utf-8")
            found = release.collect_notices(module, target)
            self.assertEqual(len(found), 4)
            self.assertEqual((target / "internal/font/LICENSE.md").read_text(), "internal/font/LICENSE.md")
            self.assertFalse((target / "ignored.go").exists())
            with self.assertRaises(RuntimeError):
                release.collect_notices(root / "missing", root / "empty")

    def test_explicit_source_header_fallback(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            module = root / "module"
            module.mkdir()
            (module / "scan.go").write_text("// Copyright Original Authors\n// FreeType License\n\npackage scan\n",
                                           encoding="utf-8")
            with self.assertRaises(RuntimeError):
                release.collect_notices(module, root / "strict")
            files = release.collect_notices(module, root / "fallback", header_only=True)
            self.assertEqual(files, ["SOURCE-HEADERS.txt"])
            self.assertIn("Copyright Original Authors", (root / "fallback/SOURCE-HEADERS.txt").read_text())

    def test_archives_keep_executable_and_license_files(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            stage = root / "converter-test"
            (stage / "LICENSES").mkdir(parents=True)
            executable = stage / "converter"
            executable.write_bytes(b"binary")
            executable.chmod(0o755)
            (stage / "LICENSES/LICENSE").write_text("license", encoding="utf-8")
            for windows in (False, True):
                archive = root / ("release.zip" if windows else "release.tar.gz")
                release.archive_package(stage, archive, windows)
                if windows:
                    with zipfile.ZipFile(archive) as content:
                        self.assertIn("converter-test/LICENSES/LICENSE", content.namelist())
                        self.assertEqual(content.read("converter-test/converter"), b"binary")
                else:
                    with tarfile.open(archive) as content:
                        self.assertIn("converter-test/LICENSES/LICENSE", content.getnames())
                        self.assertEqual(content.getmember("converter-test/converter").mode & 0o111, 0o111)


if __name__ == "__main__":
    unittest.main()
