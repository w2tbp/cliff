#!/usr/bin/env python3
"""从备份归档恢复数据库与私有文件；恢复前请停止应用，恢复后需重新登录。"""
import argparse
from contextlib import closing
import datetime as dt
import os
from pathlib import Path
import re
import shutil
import sqlite3
import tempfile
import zipfile

ARCHIVE_PATTERN = re.compile(r"cliff-\d{8}T\d{6}Z-[a-f0-9]{8}\.zip")


def latest_archive(backup_dir: Path) -> Path:
    candidates = [path for path in backup_dir.glob("cliff-*.zip")
                  if ARCHIVE_PATTERN.fullmatch(path.name) and path.is_file() and not path.is_symlink()]
    if not candidates:
        raise ValueError("备份目录中没有可用归档")
    return max(candidates, key=lambda path: path.name)


def restore(backup_dir: Path, archive: Path | None, data_dir: Path, overwrite: bool) -> Path:
    backup_dir = backup_dir.resolve()
    data_dir = data_dir.resolve()
    archive = (archive or latest_archive(backup_dir)).resolve()
    if not archive.is_file():
        raise ValueError("归档不存在")
    if data_dir == backup_dir or data_dir.is_relative_to(backup_dir):
        raise ValueError("数据目录必须位于备份目录之外")
    if data_dir.exists() and any(data_dir.iterdir()):
        if not overwrite:
            raise ValueError("数据目录非空：请先停止应用，确认后用 --overwrite 将旧数据移 aside")
    with tempfile.TemporaryDirectory(prefix=".cliff-restore-", dir=data_dir.parent) as temporary:
        staging = Path(temporary) / "data"
        staging.mkdir()
        with zipfile.ZipFile(archive) as source:
            for name in source.namelist():
                if name.startswith("/") or ".." in Path(name).parts:
                    raise ValueError("归档包含非法路径")
                if name != "cliff.db" and not name.startswith("private/"):
                    raise ValueError("归档包含意外内容")
            source.extractall(staging)
        database = staging / "cliff.db"
        if not database.is_file():
            raise ValueError("归档缺少 cliff.db")
        with closing(sqlite3.connect(database)) as check:
            if check.execute("PRAGMA integrity_check").fetchone()[0] != "ok":
                raise ValueError("归档数据库完整性校验失败")
            if check.execute("PRAGMA foreign_key_check").fetchall():
                raise ValueError("归档数据库外键校验失败")
        if data_dir.exists() and any(data_dir.iterdir()):
            stamp = dt.datetime.now(dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
            aside = data_dir.with_name(data_dir.name + ".pre-restore-" + stamp)
            data_dir.replace(aside)
        elif data_dir.exists():
            data_dir.rmdir()
        os.umask(0o077)
        shutil.move(str(staging), str(data_dir))
        data_dir.chmod(0o700)
        private = data_dir / "private"
        if private.exists():
            private.chmod(0o700)
    return data_dir


def main() -> None:
    parser = argparse.ArgumentParser(description="从备份归档恢复数据库与私有文件；恢复前停止应用，恢复后需重新登录")
    parser.add_argument("--backup-dir", type=Path, required=True)
    parser.add_argument("--archive", type=Path)
    parser.add_argument("--data-dir", type=Path, required=True)
    parser.add_argument("--overwrite", action="store_true", help="数据目录非空时将旧数据移 aside 后恢复")
    args = parser.parse_args()
    try:
        result = restore(args.backup_dir, args.archive, args.data_dir, args.overwrite)
    except (OSError, sqlite3.Error, ValueError, zipfile.BadZipFile) as error:
        parser.exit(1, f"恢复失败: {error}\n")
    print(f"恢复完成: {result}；历史会话已清空，启动应用后需重新登录")


if __name__ == "__main__":
    main()