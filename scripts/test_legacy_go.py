"""固定工具链的归档校验及隔离安装测试，不访问网络或执行下载的程序。"""

import hashlib
import io
from pathlib import Path
import tarfile
import tempfile
import unittest

import install_legacy_go as legacy


def fixture(root, extra=None):
    archive = root / "go.tar.gz"
    with tarfile.open(archive, "w:gz") as output:
        directory = tarfile.TarInfo("./")
        directory.type = tarfile.DIRTYPE
        output.addfile(directory)
        files = {
            "./go-legacy-win7/bin/go": b"test compiler",
            "./go-legacy-win7/VERSION": b"go1.27.4",
        }
        if extra:
            files.update(extra)
        for name, content in files.items():
            member = tarfile.TarInfo(name)
            member.size = len(content)
            member.mode = 0o755 if name.endswith("/bin/go") else 0o644
            output.addfile(member, io.BytesIO(content))
    with archive.open("rb") as content:
        digest = hashlib.file_digest(content, "sha256").hexdigest()
    return archive, digest


class LegacyGoTests(unittest.TestCase):
    def test_checksum_is_required_before_extracting(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            archive, _ = fixture(root)
            target = root / "install"
            with self.assertRaisesRegex(ValueError, "SHA-256"):
                legacy.install_archive(archive, target, "0" * 64)
            self.assertFalse(target.exists())

    def test_isolated_install_preserves_executable_and_existing_directory(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            archive, digest = fixture(root)
            target = root / "install"
            binary = legacy.install_archive(archive, target, digest)
            self.assertEqual(binary.read_bytes(), b"test compiler")
            self.assertEqual(binary.stat().st_mode & 0o111, 0o111)
            with self.assertRaises(FileExistsError):
                legacy.install_archive(archive, target, digest)
            self.assertEqual(binary.read_bytes(), b"test compiler")

    def test_archive_cannot_escape_install_directory(self):
        for name in ("go-legacy-win7/../../escaped", "/absolute", "unexpected/bin/go"):
            with self.subTest(name=name), tempfile.TemporaryDirectory() as work:
                root = Path(work)
                archive, digest = fixture(root, {name: b"bad"})
                with self.assertRaises(ValueError):
                    legacy.install_archive(archive, root / "install", digest)
                self.assertFalse((root / "install").exists())
                self.assertFalse((root / "escaped").exists())


if __name__ == "__main__":
    unittest.main()
