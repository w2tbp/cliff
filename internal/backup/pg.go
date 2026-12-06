package backup

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

const commandOutputLimit = 2000

type pgEnvironment struct {
	env      []string
	password string
}

// pgCommandEnv 把连接串拆成 libpq 环境变量，避免凭据出现在 argv 或日志中。
func pgCommandEnv(dsn string) (pgEnvironment, error) {
	config, err := pgconn.ParseConfig(dsn)
	if err != nil {
		return pgEnvironment{}, fmt.Errorf("解析数据库连接串失败: %s", redactText(err.Error(), dsn, ""))
	}
	env := make([]string, 0, len(os.Environ())+8)
	inherited := make(map[string]string)
	for _, item := range os.Environ() {
		if strings.HasPrefix(item, "PG") {
			key, value, ok := strings.Cut(item, "=")
			if ok {
				inherited[key] = value
			}
			continue
		}
		env = append(env, item)
	}
	add := func(key, value string) {
		if value != "" {
			env = append(env, key+"="+value)
		}
	}
	add("PGHOST", config.Host)
	if config.Port != 0 {
		add("PGPORT", strconv.Itoa(int(config.Port)))
	}
	add("PGUSER", config.User)
	add("PGDATABASE", config.Database)
	add("PGPASSWORD", config.Password)
	if config.ConnectTimeout > 0 {
		add("PGCONNECT_TIMEOUT", strconv.Itoa(int(config.ConnectTimeout.Seconds())))
	}
	mode := dsnParameter(dsn, "sslmode")
	if mode == "" {
		mode = inherited["PGSSLMODE"]
	}
	add("PGSSLMODE", mode)
	for _, key := range []string{"sslrootcert", "sslcert", "sslkey"} {
		value := dsnParameter(dsn, key)
		if value == "" {
			value = inherited["PG"+strings.ToUpper(key)]
		}
		add("PG"+strings.ToUpper(key), value)
	}
	return pgEnvironment{env: env, password: config.Password}, nil
}

func dsnParameter(dsn, key string) string {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		parsed, err := url.Parse(dsn)
		if err != nil {
			return ""
		}
		return parsed.Query().Get(key)
	}
	pattern := regexp.MustCompile(`(?i)(?:^|\s)` + regexp.QuoteMeta(key) + `\s*=\s*['"]?([^'"\s]+)`)
	if match := pattern.FindStringSubmatch(dsn); match != nil {
		return match[1]
	}
	return ""
}

func redactText(message, dsn, password string) string {
	if dsn != "" {
		message = strings.ReplaceAll(message, dsn, "[database-url]")
	}
	if password != "" {
		message = strings.ReplaceAll(message, password, "******")
	}
	return message
}

func pgDump(ctx context.Context, dsn, output string) error {
	return runPostgresTool(ctx, "pg_dump", dsn, "-Fc", "--no-owner", "--no-privileges", "-f", output)
}

func pgRestore(ctx context.Context, dsn, dumpPath string, clean bool) error {
	config, err := pgconn.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("解析数据库连接串失败: %s", redactText(err.Error(), dsn, ""))
	}
	args := []string{"--dbname", config.Database, "--no-owner", "--no-privileges",
		"--exit-on-error", "--single-transaction"}
	if clean {
		args = append(args, "--clean", "--if-exists")
	}
	args = append(args, dumpPath)
	return runPostgresTool(ctx, "pg_restore", dsn, args...)
}

func runPostgresTool(ctx context.Context, name, dsn string, args ...string) error {
	binary, err := exec.LookPath(name)
	if err != nil {
		return fmt.Errorf("未找到 %s：请安装 PostgreSQL 客户端工具，且版本不低于数据库服务器版本", name)
	}
	environment, err := pgCommandEnv(dsn)
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	command := exec.CommandContext(ctx, binary, args...)
	command.Env = environment.env
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		detail = truncateOutput(redactText(detail, dsn, environment.password))
		return fmt.Errorf("%s 执行失败: %s", name, detail)
	}
	return nil
}

func truncateOutput(text string) string {
	if len(text) <= commandOutputLimit {
		return text
	}
	return "…" + text[len(text)-commandOutputLimit:]
}
