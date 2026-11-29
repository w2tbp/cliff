#!/usr/bin/env bash
set -euo pipefail
umask 077

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
jar="$root/cliff.jar"
if [[ ! -f "$jar" && -f "$root/target/cliff.jar" ]]; then jar="$root/target/cliff.jar"; fi
port=${SERVER_PORT:-8080}
data_dir=/var/lib/cliff

usage() {
  printf '用法: sudo bash scripts/install-service.sh --jar /path/to/cliff.jar [--port 8080] [--data-dir /var/lib/cliff]\n'
  printf '首次安装到 /opt/cliff，创建 cliff 系统账号、主服务和每日本地备份 timer。\n'
  printf '需要 Java 17+、Python 3.9+ 和 systemd；不会修改防火墙或配置证书。\n'
}

while (($#)); do
  case "$1" in
    --jar|--port|--data-dir)
      if (($# < 2)); then printf '缺少参数: %s\n' "$1" >&2; exit 2; fi
      case "$1" in
        --jar) jar=$2 ;;
        --port) port=$2 ;;
        --data-dir) data_dir=$2 ;;
      esac
      shift 2 ;;
    --help|-h) usage; exit 0 ;;
    *) printf '未知参数: %s\n' "$1" >&2; exit 2 ;;
  esac
done

if [[ ! "$port" =~ ^[0-9]{1,5}$ ]] || ((10#$port < 1 || 10#$port > 65535)); then
  printf '端口必须为 1～65535 的整数。\n' >&2; exit 2
fi
if [[ ! "$data_dir" =~ ^/[a-zA-Z0-9_/-]+$ || "$data_dir" == / || "$data_dir" == */../* ]]; then
  printf '数据目录须为不含空格、变量或上级路径的绝对路径。\n' >&2; exit 2
fi
if ((EUID != 0)); then printf '请使用 sudo 注册系统服务。\n' >&2; exit 2; fi
for command in java python3 systemctl useradd install realpath; do
  if ! command -v "$command" >/dev/null 2>&1; then printf '缺少依赖: %s\n' "$command" >&2; exit 2; fi
done
if [[ ! -f "$jar" ]]; then printf '找不到 JAR: %s\n' "$jar" >&2; exit 2; fi
for script in run.sh backup.py; do
  if [[ ! -f "$root/scripts/$script" ]]; then printf '缺少部署脚本: %s\n' "$script" >&2; exit 2; fi
done
if [[ -e /etc/systemd/system/cliff.service || -e /opt/cliff || -e /etc/cliff \
      || -e "$data_dir" || -e /var/backups/cliff ]] || id cliff >/dev/null 2>&1; then
  printf '目标路径或 cliff 账号已存在；为避免覆盖已有安装，本脚本仅执行首次注册。\n' >&2; exit 2
fi
java_bin=$(command -v java)
java_bin=$(realpath "$java_bin")
version=$("$java_bin" -version 2>&1)
if [[ ! "$version" =~ version[[:space:]]+\"([0-9]+) ]] || ((BASH_REMATCH[1] < 17)); then
  printf '需要 Java 17 或更高版本。\n' >&2; exit 2
fi
if ! python3 -c 'import sys; sys.exit(sys.version_info < (3, 9))'; then
  printf '备份需要 Python 3.9 或更高版本。\n' >&2; exit 2
fi
python_bin=$(command -v python3)
python_bin=$(realpath "$python_bin")
jar=$(realpath "$jar")
useradd --system --user-group --home-dir "$data_dir" --no-create-home --shell /usr/sbin/nologin cliff
install -d -m 755 /opt/cliff /opt/cliff/scripts
install -d -o cliff -g cliff -m 700 "$data_dir" /var/backups/cliff
install -d -o root -g cliff -m 750 /etc/cliff
install -o root -g root -m 644 "$jar" /opt/cliff/cliff.jar
install -o root -g root -m 755 "$root/scripts/run.sh" /opt/cliff/scripts/run.sh
install -o root -g root -m 755 "$root/scripts/backup.py" /opt/cliff/scripts/backup.py

cat > /etc/cliff/runtime.env <<EOF
SERVER_PORT=$((10#$port))
CLIFF_DATA_DIR=$data_dir
CLIFF_REGISTRATION_OPEN=false
JAVA_BIN=$java_bin
JAVA_OPTS="-Xms128m -Xmx768m"
SPRING_CONFIG_ADDITIONAL_LOCATION=optional:file:/etc/cliff/
# 登录/注册/模型设置请求体默认使用 X25519 + AES-256-GCM 自动加密，无需配置
EOF
chown root:cliff /etc/cliff/runtime.env
chmod 640 /etc/cliff/runtime.env

cat > /etc/systemd/system/cliff.service <<EOF
[Unit]
Description=Cliff personal reading workspace
After=network.target

[Service]
Type=simple
User=cliff
Group=cliff
WorkingDirectory=/opt/cliff
EnvironmentFile=/etc/cliff/runtime.env
ExecStart=/opt/cliff/scripts/run.sh
Restart=on-failure
RestartSec=5
TimeoutStopSec=45
UMask=0077
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=$data_dir
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6

[Install]
WantedBy=multi-user.target
EOF

cat > /etc/systemd/system/cliff-backup.service <<EOF
[Unit]
Description=Cliff local consistent backup
After=cliff.service

[Service]
Type=oneshot
User=cliff
Group=cliff
ExecStart=$python_bin /opt/cliff/scripts/backup.py --data-dir $data_dir --backup-dir /var/backups/cliff --keep-days 7
UMask=0077
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=$data_dir /var/backups/cliff
EOF

cat > /etc/systemd/system/cliff-backup.timer <<'EOF'
[Unit]
Description=Daily Cliff backup

[Timer]
OnCalendar=daily
RandomizedDelaySec=15m
Persistent=true
Unit=cliff-backup.service

[Install]
WantedBy=timers.target
EOF
chmod 644 /etc/systemd/system/cliff.service /etc/systemd/system/cliff-backup.service /etc/systemd/system/cliff-backup.timer
systemctl daemon-reload
systemctl enable --now cliff.service
systemctl enable --now cliff-backup.timer
printf '服务已注册，端口 %s；日志: journalctl -u cliff -f\n' "$port"
printf '端口等本地配置: /etc/cliff/runtime.env；修改后执行 systemctl restart cliff。\n'
printf '默认允许明文 HTTP，仅建议在可信内网使用；公网暴露前必须由前置代理配置 TLS。\n'
printf '登录/注册/模型设置请求体已默认自动加密，无需额外配置。\n'
