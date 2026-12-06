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
	"strings"
	"syscall"
	"time"

	"cliff/internal/appdir"
	"cliff/internal/applog"
	"cliff/internal/backup"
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
	case "backup":
		createBackup(version, os.Args[2:])
	case "restore":
		restoreBackup(version, os.Args[2:])
	case "version":
		fmt.Println(version)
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
  serve          启动服务（-addr、-data-dir、-database-url 覆盖环境变量）
  backup         生成一体化备份（-o <file>、-data-dir、-database-url）
  restore        恢复备份（<file>、-data-dir、-database-url、-force）
  version        打印版本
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
	release, err := store.AcquireServiceLock(context.Background(), db.DB)
	if err != nil {
		logger.Fatalf("无法启动服务: %v（同一个数据库只允许一个 cliff 服务实例）", err)
	}
	defer release()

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

func createBackup(version string, args []string) {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	dataDir := fs.String("data-dir", "", "数据目录（默认 CLIFF_DATA_DIR 或 ./data）")
	databaseURL := fs.String("database-url", "", "PostgreSQL 连接串（默认 CLIFF_DATABASE_URL）")
	output := fs.String("o", "", "备份归档输出路径（必须不存在）")
	_ = fs.Parse(args)

	cfg := resolveConfig(*dataDir, "", *databaseURL)
	dirs, err := appdir.Resolve(cfg.DataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "数据目录不可用: %v\n", err)
		os.Exit(1)
	}
	result, err := backup.Create(context.Background(), backup.CreateOptions{
		Dirs: dirs, DatabaseURL: cfg.DatabaseURL, OutputPath: *output, AppVersion: version,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "备份失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("备份完成：%s（%d 字节，迁移版本 %d）\n", result.OutputPath, result.Size, result.MigrationVersion)
	if result.IncludesModelKey {
		fmt.Println("已包含 private/model.key")
	} else {
		fmt.Println("未找到 private/model.key，归档仅包含数据库")
	}
	fmt.Println("归档包含数据库与模型密钥，请加密存储并限制访问权限。")
}

func restoreBackup(version string, args []string) {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	dataDir := fs.String("data-dir", "", "数据目录（默认 CLIFF_DATA_DIR 或 ./data）")
	databaseURL := fs.String("database-url", "", "PostgreSQL 连接串（默认 CLIFF_DATABASE_URL）")
	force := fs.Bool("force", false, "目标数据库非空时允许覆盖")
	archive, rest := extractArchive(args)
	_ = fs.Parse(rest)
	if archive == "" || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "用法: cliff restore <备份归档> [-data-dir] [-database-url] [-force]")
		os.Exit(2)
	}

	cfg := resolveConfig(*dataDir, "", *databaseURL)
	dirs, err := appdir.Resolve(cfg.DataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "数据目录不可用: %v\n", err)
		os.Exit(1)
	}
	result, err := backup.Restore(context.Background(), backup.RestoreOptions{
		Dirs: dirs, DatabaseURL: cfg.DatabaseURL, ArchivePath: archive, Force: *force,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "恢复失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("恢复完成：cliff %s，迁移版本 %d\n", result.AppVersion, result.MigrationVersion)
	if result.ReplacedExisting {
		fmt.Println("已覆盖非空目标数据库（--force）")
	}
	if result.RestoredModelKey {
		fmt.Println("已恢复 private/model.key（0600）")
	} else {
		fmt.Println("备份中没有 private/model.key，未改动本地密钥")
	}
	fmt.Printf("下一步：确认 CLIFF_DATABASE_URL 指向目标库，运行 cliff serve -data-dir %s，并访问 /api/v1/health 验证。\n", dirs.Root)
}

func resolveConfig(dataDir, addr, databaseURL string) config.Config {
	cfg := config.FromEnv()
	if dataDir != "" {
		cfg.DataDir = dataDir
	}
	if addr != "" {
		cfg.Addr = addr
	}
	if databaseURL != "" {
		cfg.DatabaseURL = databaseURL
	}
	return cfg
}

// extractArchive 允许归档路径与 flag 任意排序，避免 flag 包在位置参数处停止解析。
func extractArchive(args []string) (string, []string) {
	valueFlags := map[string]bool{"data-dir": true, "database-url": true}
	archive := ""
	rest := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			if archive == "" && index+1 < len(args) {
				archive = args[index+1]
				rest = append(rest, args[index+2:]...)
			} else {
				rest = append(rest, args[index:]...)
			}
			break
		}
		if archive == "" && !strings.HasPrefix(arg, "-") {
			archive = arg
			continue
		}
		if strings.HasPrefix(arg, "-") && !strings.Contains(arg, "=") {
			if valueFlags[strings.TrimLeft(arg, "-")] && index+1 < len(args) {
				rest = append(rest, arg, args[index+1])
				index++
				continue
			}
		}
		rest = append(rest, arg)
	}
	return archive, rest
}
