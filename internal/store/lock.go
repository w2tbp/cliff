package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// serviceLockKey 是服务实例锁；同一个数据库只允许一个 cliff 进程写入，
// 也让 restore 能在恢复前确认服务已停止。
const serviceLockKey = int64(0x636C6966665F7376)

// ErrServiceRunning 表示数据库已被另一个 cliff 服务实例占用。
var ErrServiceRunning = errors.New("cliff 服务正在运行")

// AcquireServiceLock 在独立连接上持有会话级 advisory lock，直到返回的释放函数被调用。
func AcquireServiceLock(ctx context.Context, db *sql.DB) (func(), error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("获取服务锁连接失败: %w", err)
	}
	var acquired bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", serviceLockKey).Scan(&acquired); err != nil {
		conn.Close()
		return nil, fmt.Errorf("获取服务锁失败: %w", err)
	}
	if !acquired {
		conn.Close()
		return nil, ErrServiceRunning
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", serviceLockKey)
		conn.Close()
	}, nil
}
