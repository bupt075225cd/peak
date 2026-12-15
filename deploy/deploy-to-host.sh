#!/usr/bin/env bash
# 远程一键部署：把编排文件与生产 .env 推送到目标主机并拉起服务。
# 在「能 SSH 到目标主机」的机器上执行（本仓库沙箱环境与内网不通时，用你的办公机/跳板机）。
#
# 用法：
#   ./deploy-to-host.sh [选项] <user>@<host> [端口]
# 选项（可任意组合）：
#   -d             开发调试模式：额外上传并叠加 docker-compose.dev.yml
#                  （开启 LOG_DEV/AUTH_MASTER_CODE，超级验证码 000000 可登录）
#   --obs          同时部署可选观测栈（Prometheus/Loki/Alloy/Grafana，profiles: observability）
#   -a <apps>      选择部署的应用（逗号分隔：mistake / poetry / ledger；缺省=全部应用）。
#                  core（gateway/user-service/web）始终部署；
#                  示例：-a poetry          仅古诗文应用
#                        -a ledger          仅家庭资产账本（需在 .env.production 注入账本密钥）
#                        -a mistake,poetry,ledger  全部应用（等价缺省）
#   -s "<services>" 指定服务子集（空格分隔，绕过 profile 直接按服务名部署）；
#                  示例：-s "poetry-service web"
#                  与 -a 互斥：同时给出时 -s 优先生效。
# 前置：
#   1) 已能 ssh <user>@<host>（密钥或交互输密码均可）
#   2) deploy/.env.production 已按模板填好真实值
#      （--obs 时 GRAFANA_ADMIN_PASSWORD 必须为强密码）
#   3) deploy/deploy.env（可选）配置 ACR 登录：ACR_USER / ACR_PASS
set -euo pipefail

DEV=0
OBS=0
APPS=""
SERVICES=""
# 解析选项（可任意组合）
while [ "${1:-}" = "-d" ] || [ "${1:-}" = "--obs" ] || [ "${1:-}" = "-a" ] || [ "${1:-}" = "-s" ]; do
  case "$1" in
    -d) DEV=1 ;;
    --obs) OBS=1 ;;
    -a) APPS=${2:?"-a 需要应用列表（如 mistake,poetry）"}; shift ;;
    -s) SERVICES=${2:?"-s 需要服务列表（如 \"poetry-service web\"）"}; shift ;;
  esac
  shift
done

TARGET=${1:?用法: ./deploy-to-host.sh [-d] [--obs] [-a <apps>] [-s "<services>"] <user>@<host> [端口]}
PORT=${2:-22}
REMOTE_DIR=/opt/peak

# 合法应用名（对应编排文件中的 profile：mistake / poetry / ledger）
ALL_PROFILES="mistake poetry ledger"
PROFILE_ARGS=""
if [ -n "$APPS" ]; then
  IFS=',' read -ra APP_LIST <<< "$APPS"
  for app in "${APP_LIST[@]}"; do
    app=$(echo "$app" | xargs) # 去首尾空白
    case "$app" in
      mistake|poetry|ledger) PROFILE_ARGS="$PROFILE_ARGS --profile $app" ;;
      *) echo "✗ 未知应用: $app（可选：mistake / poetry / ledger）"; exit 1 ;;
    esac
  done
else
  # 缺省部署全部应用（core 始终启动，业务服务经 profile 激活）
  for app in $ALL_PROFILES; do
    PROFILE_ARGS="$PROFILE_ARGS --profile $app"
  done
fi

cd "$(dirname "$0")/.."
[ -f deploy/.env.production ] || { echo "✗ 缺少 deploy/.env.production，请按 .env.production.example 填写"; exit 1; }
if [ "$DEV" = "1" ] && [ ! -f docker-compose.dev.yml ]; then
  echo "✗ 开发模式需要 docker-compose.dev.yml（仓库根目录）"; exit 1
fi
if [ "$OBS" = "1" ] && ! grep -q '^GRAFANA_ADMIN_PASSWORD=..*' deploy/.env.production; then
  echo "✗ --obs 需要 deploy/.env.production 中设置 GRAFANA_ADMIN_PASSWORD（强密码）"; exit 1
fi

# compose -f 参数（顺序重要：后面的文件覆盖前面的）
COMPOSE_FILES="-f docker-compose.prod.yml"
if [ "$DEV" = "1" ]; then
  COMPOSE_FILES="-f docker-compose.prod.yml -f docker-compose.dev.yml"
fi
# 观测栈走 Compose profiles：默认不部署；--obs 时激活 observability profile
OBS_ARGS=""
if [ "$OBS" = "1" ]; then
  OBS_ARGS="--profile observability"
fi

# 部署范围二选一：
#   -s "<services>" 服务子集：绕过 profile 直接按服务名拉取与启动（置于子命令之后）
#   -a / 缺省       应用选择：经 profile 激活（--profile 为 compose 顶层参数，置于子命令之前）
if [ -n "$SERVICES" ]; then
  PROFILE_ARGS=""
  SCOPE_DESC="服务子集: $SERVICES"
else
  SCOPE_DESC="应用: ${APPS:-全部（mistake + poetry + ledger）}"
fi

echo "==> 上传部署文件到 $TARGET:$REMOTE_DIR（模式：$([ "$DEV" = "1" ] && echo 开发调试 || echo 生产)$([ "$OBS" = "1" ] && echo " + 观测栈" || echo "")，$SCOPE_DESC）"
ssh -p "$PORT" "$TARGET" "mkdir -p $REMOTE_DIR/deploy"
scp -P "$PORT" docker-compose.prod.yml "$TARGET:$REMOTE_DIR/"
if [ "$DEV" = "1" ]; then scp -P "$PORT" docker-compose.dev.yml "$TARGET:$REMOTE_DIR/"; fi
scp -P "$PORT" deploy/.env.production "$TARGET:$REMOTE_DIR/.env.production"

# 可观测栈配置：仅 --obs 时上传（默认轻量部署，远端不留观测配置）
# prometheus / loki / alloy 配置 + grafana provisioning（看板、数据源、告警规则）
if [ "$OBS" = "1" ]; then
  scp -P "$PORT" deploy/prometheus.yml "$TARGET:$REMOTE_DIR/deploy/"
  ssh -p "$PORT" "$TARGET" "mkdir -p $REMOTE_DIR/deploy/loki $REMOTE_DIR/deploy/alloy \
    $REMOTE_DIR/deploy/grafana/provisioning/datasources $REMOTE_DIR/deploy/grafana/provisioning/dashboards \
    $REMOTE_DIR/deploy/grafana/provisioning/alerting $REMOTE_DIR/deploy/grafana/dashboards"
  scp -P "$PORT" deploy/loki/loki-config.yml "$TARGET:$REMOTE_DIR/deploy/loki/"
  scp -P "$PORT" deploy/alloy/config.alloy "$TARGET:$REMOTE_DIR/deploy/alloy/"
  # grafana provisioning（含数据源/看板/告警三件套）+ 看板整体传输（tar 管道，避免 scp -r 目录嵌套与 "/." 兼容问题）
  tar -C deploy -cf - grafana | ssh -p "$PORT" "$TARGET" "tar -C $REMOTE_DIR/deploy -xf -"
fi

# 可选：在目标主机登录阿里云 ACR（私有仓库需要）
if [ -f deploy/deploy.env ]; then
  echo "==> 登录阿里云 ACR"
  . ./deploy/deploy.env
  ssh -p "$PORT" "$TARGET" "docker login --username='$ACR_USER' --password-stdin \
    crpi-vb458bo8ja2welze.cn-chengdu.personal.cr.aliyuncs.com" <<< "$ACR_PASS"
fi

echo "==> 拉取镜像并启动"
ssh -t -p "$PORT" "$TARGET" "cd $REMOTE_DIR && \
  docker compose --env-file .env.production $OBS_ARGS $PROFILE_ARGS $COMPOSE_FILES pull $SERVICES && \
  docker compose --env-file .env.production $OBS_ARGS $PROFILE_ARGS $COMPOSE_FILES up -d $SERVICES && \
  docker compose --env-file .env.production $OBS_ARGS $PROFILE_ARGS $COMPOSE_FILES ps $SERVICES"

if [ "$DEV" = "1" ]; then
  echo "✓ 开发环境部署完成，超级验证码 000000 可登录，访问 https://<域名>/（需已按 deploy/README.md 放置 TLS 证书；HTTP 80 会 301 跳转 HTTPS）"
else
  echo "✓ 部署完成，访问 https://<域名>/（需已按 deploy/README.md 放置 TLS 证书；HTTP 80 会 301 跳转 HTTPS）"
fi
if [ "$OBS" = "1" ]; then
  echo "✓ 观测栈已启动：Grafana http://<主机IP>:3001（看板 + 告警，Prometheus/Loki/Alloy 内网）"
else
  echo "ℹ 观测栈未部署（默认轻量模式）；如需开启：./deploy-to-host.sh --obs <user>@<host>"
fi
