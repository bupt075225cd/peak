#!/usr/bin/env bash
# 启动 Vite 调测服务并记录真实 PID。
#
# 用法: run-web.sh <pidfile> [vite 参数...]
#
# 说明: node/vite 会把 SIGHUP 恢复为默认动作，普通 nohup 在父 shell 退出后仍会被挂断，
#       因此用 setsid 脱离会话；PID 由内层 shell 在 exec 前写入，确保与真实进程一致。
set -euo pipefail

pidfile=${1:?pidfile required}
shift

cd "$(dirname "$0")/../web"

# 本地 HTTPS 调测：WEB_HTTPS=true 时若证书不存在，生成自签 localhost 证书。
# 证书位于 web/certs/（已 gitignore），浏览器首次访问需手动信任/继续访问。
if [ "${WEB_HTTPS:-false}" = "1" ] || [ "${WEB_HTTPS:-false}" = "true" ]; then
  cert=${WEB_HTTPS_CERT:-certs/localhost.pem}
  key=${WEB_HTTPS_KEY:-certs/localhost-key.pem}
  if [ ! -s "$cert" ] || [ ! -s "$key" ]; then
    command -v openssl >/dev/null 2>&1 || { echo "✗ 未找到 openssl，无法生成自签 HTTPS 证书" >&2; exit 1; }
    mkdir -p "$(dirname "$cert")" "$(dirname "$key")"
    openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
      -keyout "$key" -out "$cert" \
      -subj "/CN=localhost" \
      -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" >/dev/null 2>&1
    chmod 600 "$key"
    echo "==> 已生成自签 HTTPS 证书: $cert / $key"
  fi
  export WEB_HTTPS=1 WEB_HTTPS_CERT="$cert" WEB_HTTPS_KEY="$key"
fi

exec setsid bash -c 'echo $$ > "$0"; exec "$@"' "$pidfile" ./node_modules/.bin/vite "$@"
