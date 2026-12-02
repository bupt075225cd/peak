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

exec setsid bash -c 'echo $$ > "$0"; exec "$@"' "$pidfile" ./node_modules/.bin/vite "$@"
