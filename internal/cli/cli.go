// Package cli 是二进制全部子命令的入口：serve、backup、restore、version。
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cliff/internal/appdir"
	"cliff/internal/applog"
	"cliff/internal/config"
	"cliff/internal/server"
	"cliff/internal/store"
)

func Main(version string) {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		serve(version, os.Args[2:])
	case "version":
		fmt.Println(version)
	case "backup", "restore":
		fmt.Fprintf(os.Stderr, "%s 尚未实现\n", os.Args[1])
		os.Exit(1)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `用法: cliff <命令> [参数]

命令:
  serve     启动服务（-addr、-data-dir、-database-url 覆盖环境变量）
  backup    备份数据目录（尚未实现）
  restore   恢复备份（尚未实现）
  version   打印版本
`)
}

func serve(version string, args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	dataDir := fs.String("data-dir", "", "数据目录（默认 CLIFF_DATA_DIR 或 ./data）")
	addr := fs.String("addr", "", "监听地址（默认 CLIFF_BIND_ADDRESS:SERVER_PORT）")
	databaseURL := fs.String("database-url", "", "PostgreSQL 连接串（默认 CLIFF_DATABASE_URL）")
	_ = fs.Parse(args)

	cfg := config.FromEnv()
	if *dataDir != "" {
		cfg.DataDir = *dataDir
	}
	if *addr != "" {
		cfg.Addr = *addr
	}
	if *databaseURL != "" {
		cfg.DatabaseURL = *databaseURL
	}

	dirs, err := appdir.Resolve(cfg.DataDir)
	if err != nil {
		log.Fatalf("数据目录不可用: %v", err)
	}
	logger, closeLog := applog.Open(dirs.Logs)
	defer closeLog()
	logger.Printf("cliff %s 启动，数据目录 %s", version, dirs.Root)

	db, err := store.Open(cfg.DatabaseURL)
	if err != nil {
		logger.Fatalf("打开数据库失败: %v", err)
	}
	defer db.Close()

	handler, err := server.New(cfg, dirs, db, logger, version)
	if err != nil {
		logger.Fatalf("初始化服务失败: %v", err)
	}
	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- httpServer.ListenAndServe() }()
	logger.Printf("监听 http://%s", cfg.Addr)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case sig := <-stop:
		logger.Printf("收到 %s，开始优雅关闭", sig)
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Fatalf("服务异常退出: %v", err)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		logger.Printf("关闭超时: %v", err)
	}
}
