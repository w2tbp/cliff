#!/usr/bin/env bash
set -euo pipefail
umask 077

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
jar=${CLIFF_JAR:-"$root/cliff.jar"}
if [[ ! -f "$jar" && -f "$root/target/cliff.jar" ]]; then jar="$root/target/cliff.jar"; fi
port=${SERVER_PORT:-8080}
data_dir=${CLIFF_DATA_DIR:-"$root/data"}
dev=false

usage() {
  printf '用法: bash scripts/run.sh [--jar 文件] [--port 8080] [--data-dir 目录] [--dev]\n'
  printf '默认允许内网明文 HTTP（不要暴露公网）；登录/注册/模型设置请求体默认自动加密。\n'
  printf '本地调试可设 CLIFF_TRANSPORT_ENCRYPTION=false 关闭加密；--dev 仅监听 127.0.0.1 且默认关闭加密。\n'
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
    --dev) dev=true; shift ;;
    --help|-h) usage; exit 0 ;;
    *) printf '未知参数: %s\n' "$1" >&2; usage >&2; exit 2 ;;
  esac
done

if [[ ! "$port" =~ ^[0-9]{1,5}$ ]] || ((10#$port < 1 || 10#$port > 65535)); then
  printf '端口必须为 1～65535 的整数。\n' >&2; exit 2
fi
if [[ ! -f "$jar" ]]; then printf '找不到 JAR: %s；请先执行 mvn -Pweb clean package。\n' "$jar" >&2; exit 2; fi
if [[ -z "$data_dir" ]]; then printf '数据目录不能为空。\n' >&2; exit 2; fi
java_bin=${JAVA_BIN:-java}
if ! command -v "$java_bin" >/dev/null 2>&1; then printf '需要 Java 17 或更高版本。\n' >&2; exit 2; fi
version=$("$java_bin" -version 2>&1)
if [[ ! "$version" =~ version[[:space:]]+\"([0-9]+) ]] || ((BASH_REMATCH[1] < 17)); then
  printf '需要 Java 17 或更高版本。\n' >&2; exit 2
fi
read -r -a jvm_args <<< "${JAVA_OPTS:--Xms128m -Xmx768m}"
profile_args=()
if [[ "$dev" == true ]]; then
  profile_args=(--spring.profiles.active=dev --server.address=127.0.0.1)
fi
exec "$java_bin" "${jvm_args[@]}" -jar "$jar" "--server.port=$((10#$port))" "--cliff.data-dir=$data_dir" "${profile_args[@]}"
