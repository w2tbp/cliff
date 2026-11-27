#!/usr/bin/env python3
import argparse
from contextlib import closing
import re
import datetime as dt
import os
from pathlib import Path
import sqlite3
import tempfile
import uuid
import zipfile


def backup(data_dir: Path, backup_dir: Path, keep_days: int) -> Path:
    data_dir = data_dir.resolve()
    backup_dir = backup_dir.resolve()
    database = data_dir / "cliff.db"
    if not database.is_file():
        raise ValueError("数据目录中没有 cliff.db")
    if backup_dir == data_dir or backup_dir.is_relative_to(data_dir):
        raise ValueError("备份目录必须位于数据目录之外")
    if keep_days < 1:
        raise ValueError("保留天数必须大于零")
    os.umask(0o077)
    backup_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
    backup_dir.chmod(0o700)
    stamp = dt.datetime.now(dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    destination = backup_dir / f"cliff-{stamp}-{uuid.uuid4().hex[:8]}.zip"
    with tempfile.TemporaryDirectory(prefix=".cliff-backup-", dir=backup_dir) as temporary:
        snapshot = Path(temporary) / "cliff.db"
        archive = Path(temporary) / "archive.zip"
        with closing(sqlite3.connect(database, timeout=30)) as guard:
            guard.execute("BEGIN IMMEDIATE")
            try:
                with closing(sqlite3.connect(database)) as source, closing(sqlite3.connect(snapshot)) as target:
                    source.backup(target)
                    if target.execute("PRAGMA integrity_check").fetchone()[0] != "ok":
                        raise ValueError("数据库备份完整性校验失败")
                    target.execute("DELETE FROM SPRING_SESSION_ATTRIBUTES")
                    target.execute("DELETE FROM SPRING_SESSION")
                    target.commit()
                with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=1) as output:
                    output.write(snapshot, "cliff.db")
                    private = data_dir / "private"
                    if private.exists():
                        for path in sorted(private.rglob("*")):
                            if path.is_symlink():
                                raise ValueError("私有存储中不允许符号链接")
                            if path.is_file():
                                output.write(path, path.relative_to(data_dir).as_posix())
            finally:
                guard.rollback()
        archive.replace(destination)
    cutoff = dt.datetime.now(dt.timezone.utc).timestamp() - keep_days * 86400
    for path in backup_dir.glob("cliff-*.zip"):
        if (re.fullmatch(r"cliff-\d{8}T\d{6}Z-[a-f0-9]{8}\.zip", path.name)
                and path.is_file() and not path.is_symlink() and path.stat().st_mtime < cutoff):
            path.unlink()
    return destination


def main() -> None:
    parser = argparse.ArgumentParser(description="SQLite 一致性备份及私有文件本地归档；恢复后需重新登录")
    parser.add_argument("--data-dir", type=Path, required=True)
    parser.add_argument("--backup-dir", type=Path, required=True)
    parser.add_argument("--keep-days", type=int, default=7)
    args = parser.parse_args()
    try:
        result = backup(args.data_dir, args.backup_dir, args.keep_days)
    except (OSError, sqlite3.Error, ValueError) as error:
        parser.exit(1, f"备份失败: {error}\n")
    print(f"备份完成: {result}")


if __name__ == "__main__":
    main()
