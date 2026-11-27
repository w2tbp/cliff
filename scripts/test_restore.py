import importlib.util
from pathlib import Path
import sqlite3
import tempfile
import unittest
import zipfile

spec = importlib.util.spec_from_file_location("cliff_backup", Path(__file__).with_name("backup.py"))
backup = importlib.util.module_from_spec(spec)
spec.loader.exec_module(backup)
spec = importlib.util.spec_from_file_location("cliff_restore", Path(__file__).with_name("restore.py"))
restore = importlib.util.module_from_spec(spec)
spec.loader.exec_module(restore)


def seed(data: Path) -> None:
    private = data / "private" / "texts" / "book"
    private.mkdir(parents=True)
    (private / "working.txt").write_text("恢复验收原文", encoding="utf-8")
    connection = sqlite3.connect(data / "cliff.db")
    try:
        connection.executescript(
            "CREATE TABLE accounts(id TEXT); INSERT INTO accounts VALUES ('reader');"
            "CREATE TABLE SPRING_SESSION(id TEXT);"
            "CREATE TABLE SPRING_SESSION_ATTRIBUTES(id TEXT);"
        )
        connection.commit()
    finally:
        connection.close()


class RestoreTest(unittest.TestCase):
    def test_restore_roundtrip_and_overwrite_moves_old_aside(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            data = root / "data"
            seed(data)
            backups = root / "backups"
            backup.backup(data, backups, 7)
            target = root / "restored"
            restore.restore(backups, None, target, False)
            self.assertEqual((target / "private" / "texts" / "book" / "working.txt").read_text(encoding="utf-8"),
                             "恢复验收原文")
            connection = sqlite3.connect(target / "cliff.db")
            try:
                self.assertEqual(connection.execute("SELECT id FROM accounts").fetchone()[0], "reader")
            finally:
                connection.close()
            with self.assertRaises(ValueError):
                restore.restore(backups, None, target, False)
            restore.restore(backups, None, target, True)
            asides = list(root.glob("restored.pre-restore-*"))
            self.assertEqual(len(asides), 1)
            self.assertTrue((asides[0] / "cliff.db").is_file())
            self.assertTrue((target / "cliff.db").is_file())

    def test_rejects_zip_slip_and_unexpected_entries(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            backups = root / "backups"
            backups.mkdir()
            evil = backups / "cliff-20260101T000000Z-abcdef01.zip"
            with zipfile.ZipFile(evil, "w") as archive:
                archive.writestr("cliff.db", b"")
                archive.writestr("../evil.txt", b"evil")
            with self.assertRaises(ValueError):
                restore.restore(backups, evil, root / "data", False)
            other = backups / "cliff-20260101T000000Z-abcdef02.zip"
            with zipfile.ZipFile(other, "w") as archive:
                archive.writestr("cliff.db", b"")
                archive.writestr("private/../../evil.txt", b"evil")
            with self.assertRaises(ValueError):
                restore.restore(backups, other, root / "data", False)

    def test_rejects_missing_archive_and_backup_inside_data(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            backups = root / "backups"
            backups.mkdir()
            with self.assertRaises(ValueError):
                restore.restore(backups, None, root / "data", False)
            data = root / "data"
            seed(data)
            archive = backup.backup(data, root / "backups", 7)
            with self.assertRaises(ValueError):
                restore.restore(root / "backups", archive, root / "backups" / "inside", False)


if __name__ == "__main__":
    unittest.main()