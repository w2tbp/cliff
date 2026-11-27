import importlib.util
from contextlib import closing
from pathlib import Path
import sqlite3
import tempfile
import unittest
import zipfile

spec = importlib.util.spec_from_file_location("cliff_backup", Path(__file__).with_name("backup.py"))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class BackupTest(unittest.TestCase):
    def test_live_wal_snapshot_keeps_accounts_and_originals_but_not_sessions(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            data = root / "data"
            private = data / "private"
            private.mkdir(parents=True)
            (private / "中文小说.txt").write_text("仅用于测试的原文", encoding="utf-8")
            connection = sqlite3.connect(data / "cliff.db")
            try:
                connection.execute("PRAGMA journal_mode=WAL")
                connection.executescript(
                    "CREATE TABLE accounts(id TEXT); INSERT INTO accounts VALUES ('reader');"
                    "CREATE TABLE SPRING_SESSION(id TEXT); INSERT INTO SPRING_SESSION VALUES ('session');"
                    "CREATE TABLE SPRING_SESSION_ATTRIBUTES(id TEXT); INSERT INTO SPRING_SESSION_ATTRIBUTES VALUES ('secret');"
                )
                connection.commit()
                archive = module.backup(data, root / "backups", 7)
                with zipfile.ZipFile(archive) as source:
                    self.assertEqual(source.read("private/中文小说.txt").decode("utf-8"), "仅用于测试的原文")
                    restored = root / "restored.db"
                    restored.write_bytes(source.read("cliff.db"))
                with closing(sqlite3.connect(restored)) as result:
                    self.assertEqual(result.execute("PRAGMA integrity_check").fetchone()[0], "ok")
                    self.assertEqual(result.execute("SELECT id FROM accounts").fetchone()[0], "reader")
                    self.assertEqual(result.execute("SELECT COUNT(*) FROM SPRING_SESSION").fetchone()[0], 0)
                    self.assertEqual(result.execute("SELECT COUNT(*) FROM SPRING_SESSION_ATTRIBUTES").fetchone()[0], 0)
                self.assertEqual(connection.execute("SELECT COUNT(*) FROM SPRING_SESSION").fetchone()[0], 1)
            finally:
                connection.close()

    def test_rejects_missing_database(self):
        with tempfile.TemporaryDirectory() as temporary:
            with self.assertRaises(ValueError):
                module.backup(Path(temporary) / "missing", Path(temporary) / "backups", 7)

    def test_rejects_backups_inside_data_directory(self):
        with tempfile.TemporaryDirectory() as temporary:
            data = Path(temporary)
            (data / "cliff.db").touch()
            with self.assertRaises(ValueError):
                module.backup(data, data / "backups", 7)


if __name__ == "__main__":
    unittest.main()
