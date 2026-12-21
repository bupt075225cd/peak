# 生产部署指南

本文档说明 Peak 各微服务在生产环境的部署方式。核心思路：**CI 构建镜像推送 ACR + 部署机拉取镜像 + 环境变量注入配置 + Docker Compose 编排**。

## 架构

```
                    ┌─────────────┐
                    │   客户端    │
                    └──────┬──────┘
                      HTTPS :443（web 容器 Nginx 终止 TLS）
                    ┌──────▼──────┐
                    │   web/nginx │  静态资源 + /api 反代
                    └──────┬──────┘
                      HTTP :8080（容器内网）
                    ┌──────▼──────┐
                    │   gateway   │  统一入口/鉴权/路由/限流
                    └──────┬──────┘
              ┌────────────┼────────────┐
              ▼            ▼            ▼
       question-svc  recognition-svc  user-svc
              │            │
              ▼            ▼
         PostgreSQL  本地存储/S3 + 阿里云AI
```

- `web` 是对外唯一入口：Nginx 在 443 终止 TLS（80 强制 301 跳转 HTTPS，并下发 HSTS），静态资源与 `/api` 都由它承接
- 仅浏览器到站点边缘的流量加密；web → gateway → 各微服务之间仍是容器内明文 HTTP，不需要额外 TLS
- `gateway` 仅绑定宿主机回环 `127.0.0.1:8080`（供本机排障），不对公网暴露；其余服务仅内网访问（`expose` 不映射端口）
- 各服务通过容器网络内服务名互相访问（如 `question-service:8081`）

## 前置要求

- Docker 20.10+ 与 Docker Compose v2
- 可访问阿里云 ACR（私有仓库需 `docker login`，凭证见 `deploy/deploy.env.example`）

### 资源要求

观测栈（Prometheus/Loki/Alloy/Grafana，4 容器）为**可选部署**，两种模式：

| 模式 | 容器数 | 最低配置 | 说明 |
|---|---|---|---|
| 默认（轻量） | 6 个业务容器 | 2C / 4G / 40G | postgres + 4 后端 + web，无观测栈 |
| 含观测栈 | 12 个容器 | 4C / 8G / 80G SSD | 增加观测栈，数据卷持续增长 |

## 1. 获取镜像

业务镜像由 CI（`docker-push` job）在每次 `push` 到 `main` 后自动构建并推送到阿里云 ACR，
镜像地址形如 `crpi-xxx.cn-chengdu.personal.cr.aliyuncs.com/peak2026/peak-<服务名>:<tag>`，
tag 同时打 commit sha（精确版本）与 `latest`（最新版）。**部署机不需要源码与构建环境。**

如需本地构建（如离线环境应急），各服务多阶段 Dockerfile 仍在仓库中：

```bash
# 从仓库根目录构建全部服务镜像
docker compose -f docker-compose.prod.yml build   # 编排需临时加回 build: 配置

# 或单独构建某个服务
docker build -f apps/gateway/Dockerfile -t peak-gateway .
docker build -f web/Dockerfile -t peak-web ./web
```

> 构建采用 Go workspace 上下文，`.dockerignore` 已排除测试/无关文件以加速构建。

## 2. 配置注入（环境变量）

各服务的 `config.yaml` 使用 `${VAR:-default}` 占位符，支持环境变量覆盖：

| 配置项 | 环境变量 | 默认值 | 说明 |
|---|---|---|---|
| 端口 | `SERVER_PORT` | 8080/8081/8082 | 各服务端口 |
| 日志模式 | `LOG_DEV` | true | 生产应设 `false` |
| 数据库 DSN | `DB_DSN` | 本地 PostgreSQL | 生产由 `POSTGRES_*` 组合指向 postgres 服务 |
| 数据库方言 | `DB_DIALECT` | postgres | postgres/sqlite |
| 识别 Provider | `RECOGNITION_PROVIDER` | mock | mock/aliyun |
| 阿里云密钥 | `ALIYUN_ACCESS_KEY_ID` 等 | 空 | 生产必填（aliyun 模式） |
| 追踪端点 | `TRACING_ENDPOINT` | 空 | 留空则不启用 OTel（观测栈未部署时保持留空） |

### 敏感配置管理

**切勿**将数据库密码、阿里云密钥写入 `config.yaml` 或提交到仓库。生产部署使用
`.env.production`（已 gitignore），模板见 [`deploy/.env.production.example`](.env.production.example)：

```bash
cp deploy/.env.production.example deploy/.env.production
vi deploy/.env.production   # 填入 JWT_SECRET、PostgreSQL 密码、S3 凭证、识别密钥、IMAGE_TAG 等
```

Docker Compose 通过 `--env-file .env.production` 读取。

## 3. 启动

```bash
# 登录镜像仓库（私有仓库必须，一次即可）
docker login --username=<ACR用户名> <ACR实例地址>

# 拉取镜像并后台启动（默认轻量模式；业务服务按应用分组，需激活对应 profile）
# 全部应用：--profile mistake --profile poetry --profile ledger；core（gateway/user-service/web）始终启动
docker compose --env-file .env.production -f docker-compose.prod.yml \
  --profile mistake --profile poetry --profile ledger pull
docker compose --env-file .env.production -f docker-compose.prod.yml \
  --profile mistake --profile poetry --profile ledger up -d

# 应用级选择部署：
#   仅古诗文应用：--profile poetry        仅错题本应用：--profile mistake
#   仅家庭账本：  --profile ledger        （core + asset-service，需先注入账本密钥）
#   指定单个服务：up -d poetry-service    （显式目标可无视 profile）
# 需要观测栈时，追加 --profile observability（GRAFANA_ADMIN_PASSWORD 必须已设强密码）
# docker compose --env-file .env.production --profile observability -f docker-compose.prod.yml up -d
```

也可在能 SSH 到目标主机的机器上一键完成（上传文件 + 登录 + 拉取 + 启动）：

```bash
./deploy/deploy-to-host.sh root@<host>          # 生产模式（全部应用，轻量，不含观测栈）
./deploy/deploy-to-host.sh -a poetry root@<host>          # 仅古诗文应用（core + poetry）
./deploy/deploy-to-host.sh -a ledger root@<host>          # 仅家庭资产账本（core + asset-service）
./deploy/deploy-to-host.sh -a mistake,poetry,ledger root@<host>  # 全部应用（等价缺省）
./deploy/deploy-to-host.sh -s "poetry-service web" root@<host>  # 指定服务子集
./deploy/deploy-to-host.sh --obs root@<host>    # 生产模式 + 观测栈
./deploy/deploy-to-host.sh -d root@<host>       # 开发调试模式：额外上传并叠加
                                                # docker-compose.dev.yml（LOG_DEV/AUTH_MASTER_CODE
                                                # 置 true，超级验证码 000000 可登录）
./deploy/deploy-to-host.sh -d --obs root@<host> # 开发调试 + 观测栈（可任意组合）
```

启动后服务分布：

| 服务 | 容器内端口 | 对外访问 |
|---|---|---|
| web（前端） | 80 / 443 | `https://<域名>/`（80 自动 301 跳转 HTTPS） |
| gateway | 8080 | 仅宿主机 `127.0.0.1:8080`（web 经内网反代 `/api`） |
| question-service | 8081 | 仅内网 |
| recognition-service | 8082 | 仅内网 |
| asset-service | 8085 | 仅内网（`--profile ledger`） |
| postgres | 5432 | 仅内网 |
| prometheus | 9090 | `http://<host>:9090`（仅 `--obs` 开启观测栈时） |

> 前端 `web` 容器内 Nginx 已配置将 `/api` 反代到 `gateway:8080`，因此生产环境浏览器直接访问 `https://<域名>/` 即可同时访问前端与后端 API。部署前需按下文「HTTPS / TLS 证书」放置证书，否则 web 容器无法启动。

### 家庭资产账本密钥注入与轮换

asset-service 的加密密钥**不在编排里写默认值**，缺失时容器直接启动失败（fail-fast，避免带弱密钥上线）：

```bash
# .env.production（每把 32 字节随机值的 base64，分别生成，勿复用）
LEDGER_MASTER_KEY=$(openssl rand -base64 32)
LEDGER_ID_KEY=$(openssl rand -base64 32)
LEDGER_MAC_KEY=$(openssl rand -base64 32)
LEDGER_KEY_VERSION=1
# 编排内已固定 LEDGER_ALLOW_DEV_KEYS=false，禁止内置开发密钥上生产
```

- **三把密钥分工**：主密钥派生每用户 DEK（HKDF）、伪名密钥把 user_id 映射为 `owner_ref`、MAC 密钥做行级完整性校验
- **丢失主密钥 = 数据永久不可解**，务必纳入密钥管理系统的备份与权限控制（与数据库备份分开存放）
- **轮换主密钥**：新值写入 `LEDGER_MASTER_KEY` 并把 `LEDGER_KEY_VERSION` 加 1，旧值写入
  `LEDGER_MASTER_KEY_PREVIOUS`（仅用于解密历史数据），重启后新写入数据使用新版本；
  历史条目仍按其 `key_version` 解密，全部重写完成后再移除旧密钥
- **伪名密钥 / MAC 密钥轮换**会破坏历史数据的可关联性（伪名为派生值，MAC 需重签），
  需配合一次全量重写，不建议在线轮换
- **注销生效**：用户注销冷静期结束或强制立即注销后销毁 `ledger_keyrings` 中的密钥盐，密文即使留在备份中也无法解密

## 4. 健康检查与监控

- **健康检查**：四个后端服务均实现 `/healthz`，prod 编排已配置容器 healthcheck（wget 探活，15s 间隔）
- **指标**：各服务暴露 `/metrics`，Prometheus 通过服务名抓取（见 `deploy/prometheus.yml`；仅观测栈开启时被抓取）
- **数据库**：postgres 服务配置了 `pg_isready` healthcheck，`question-service`/`recognition-service` 依赖其 `service_healthy` 后才启动
- **日志**：`docker compose logs -f <service>`；开启观测栈后由 Alloy 采集入 Loki

### 可观测栈（Grafana 全家桶，可选部署）

> 观测栈整体归入 Compose profile `observability`，**默认不部署**（业务功能零损失：
> `/metrics` 端点仍在但不被抓取，日志仍可 `docker compose logs` 查看）。
> 开启/关闭方式：

```bash
# 开启（首次）：上传观测配置 + 激活 profile
./deploy/deploy-to-host.sh --obs root@<host>
# 或手动：docker compose --env-file .env.production --profile observability -f docker-compose.prod.yml up -d

# 关闭（仅停观测栈，业务容器不受影响）：按服务名 stop
# ⚠ 注意：down 是项目级操作，无论是否带 --profile 都会拆除全部容器（含业务），勿用 down 关观测栈
docker compose --env-file .env.production -f docker-compose.prod.yml stop prometheus loki alloy grafana
# 重新开启：
# docker compose --env-file .env.production --profile observability -f docker-compose.prod.yml up -d
```

组成与端口（开启时生效，共 4 个容器）：

| 服务 | 端口 | 说明 |
| --- | --- | --- |
| grafana | **3001（对外）** | 统一入口（强制登录）：预置 5 块看板 + 内置告警（Unified Alerting，provisioning 自动导入） |
| prometheus | 内网 9090 | 指标抓取与存储（保留 7 天），不含告警求值 |
| loki | 内网 3100 | 集中日志存储（容器 stdout，JSON，含 trace_id；保留 7 天） |
| alloy | 内网 | 日志采集代理（挂载 docker.sock，自动发现容器） |

> 链路追踪（Tempo）与独立告警组件（Alertmanager）已移除：追踪上报保持关闭
> （`TRACING_ENDPOINT` 留空），告警改由 Grafana 内置 Unified Alerting 求值与通知
> （规则与渠道 provisioning 见 `deploy/grafana/provisioning/alerting/`）。

**Grafana 访问**：强制账号登录（匿名访问已关闭，密码经 `.env` 的 `GRAFANA_ADMIN_PASSWORD` 注入，无默认弱口令），内网直接访问：

```bash
# 浏览器打开 http://<host>:3001，用 GRAFANA_ADMIN_USER/PASSWORD 登录
```

> 注意：管理员密码只在数据卷首次初始化时生效；已初始化后如需改密，登入 Grafana 修改，或
> `docker compose --env-file .env.production --profile observability -f docker-compose.prod.yml down grafana && docker volume rm peak_grafana-data`（会丢失看板收藏等本地改动，provisioning 内容会自动重建）。

**告警（Grafana 内置，替代原 Alertmanager）**：7 条阈值告警规则（服务存活/5xx 率/P99 延迟/识别失败率/AI 错误率/连接池等待/前端错误）随 provisioning 自动导入，在 Grafana → Alerting → Alert rules 中查看与调整。通知渠道默认是 webhook 占位，接入钉钉/飞书/邮件时修改 `deploy/grafana/provisioning/alerting/contact-points.yml` 后重启 grafana 容器生效。

**日志串联排查**：业务日志 JSON 仍含 `trace_id` 字段（响应头 `X-Trace-Id` 同源），可按字段值在 Loki 串联单请求全部日志：

**日常排查路径**：

1. Grafana「全局服务总览」看板发现 5xx 率或 P99 异常（或收到 Grafana 告警通知）
2. 从响应头 `X-Trace-Id`（或前端事件中的 trace_id）到 Loki 用 `{container="peak-gateway"} | json | trace_id="<id>"` 拉出该请求全链路日志
3. 结合指标看板（SQL/AI 耗时、错误率）定位是慢查询还是第三方 AI 抖动

## 5. 更新与回滚

版本由 `.env.production` 中的 `IMAGE_TAG` 控制（CI 为每次 main 推送都打 commit sha tag）：

```bash
# 更新到最新版
vi .env.production   # IMAGE_TAG=latest（或目标 commit sha）
docker compose --env-file .env.production -f docker-compose.prod.yml pull
docker compose --env-file .env.production -f docker-compose.prod.yml up -d

# 查看运行状态
docker compose --env-file .env.production -f docker-compose.prod.yml ps

# 回滚：把 IMAGE_TAG 改回旧 commit sha，重新 pull + up 即可
```

## 6. 前端部署

前端 `web/` 已容器化（`web/Dockerfile`），采用「Node 构建 + Nginx 托管」：

- Nginx 托管 `dist/` 静态资源，并开启 gzip 压缩与静态资源缓存
- 内置 SPA 路由回退（`try_files ... /index.html`），适配 vue-router history 模式
- 反代 `/api` 到 `gateway:8080`（见 `web/nginx.conf`）
- 443 启用 TLS（TLSv1.2/1.3）与 HSTS，80 统一 301 跳转 HTTPS；容器内 `/api` 到 gateway 仍为 HTTP

### HTTPS / TLS 证书

`web/nginx.conf` 从容器内 `/etc/nginx/certs/fullchain.pem` 与 `/etc/nginx/certs/privkey.pem` 读取证书；
`docker-compose.prod.yml` 默认把宿主机 `./deploy/certs`（可用 `.env.production` 的 `TLS_CERT_DIR` 覆盖）挂载为该目录。

#### 用 deploy-to-host.sh 部署（自动创建目录并放入证书）

`deploy-to-host.sh` 已集成证书准备：部署前自动在目标主机创建证书目录（默认 `/opt/peak/deploy/certs`，
若 `.env.production` 设置了 `TLS_CERT_DIR` 则按其路径），上传证书与私钥并设置权限（目录 700、私钥 600、证书 644）。

```bash
# 方式 A：在本地仓库 deploy/certs/ 放置证书（目录已 .gitignore，勿提交私钥）
mkdir -p deploy/certs
cp fullchain.pem deploy/certs/fullchain.pem
cp privkey.pem   deploy/certs/privkey.pem
./deploy/deploy-to-host.sh root@<host>

# 方式 B：不放到仓库目录，用 --cert/--key 显式指定本地文件
./deploy/deploy-to-host.sh --cert /path/fullchain.pem --key /path/privkey.pem root@<host>

# 方式 C：证书已在目标主机上（如远端 certbot 自动续签），跳过上传并复用
./deploy/deploy-to-host.sh --skip-cert-upload root@<host>
```

脚本上传前会用 `openssl` 校验证书格式、私钥未加密且证书与私钥匹配；本地默认证书不存在但目标主机已有证书时也会自动复用。
若手动执行 `docker compose`（不走脚本），请按上面路径自行将证书放到 `TLS_CERT_DIR`（默认部署机 `/opt/peak/deploy/certs/`）。

#### 如何获取证书

1. **云厂商免费 DV 证书（阿里云/腾讯云等控制台申请，最省事）**
   - 在 SSL 证书控制台申请免费 DV 证书并完成域名所有权验证；
   - 下载 **Nginx 格式**压缩包，得到 `*.pem`（含服务器证书与中间证书，作为 `fullchain.pem`）与 `*.key`（作为 `privkey.pem`）。
   - 域名解析需指向部署服务器；若服务器在中国大陆且绑定域名对外提供 80/443 访问，需先完成 ICP 备案。
2. **Let's Encrypt 免费证书（90 天有效期，可用 DNS-01 签发，不依赖 80 端口）**
   ```bash
   # 在能执行 DNS TXT 验证的机器上安装 certbot（如 apt install certbot）
   certbot certonly --manual --preferred-challenges dns -d <域名>
   # 按提示在域名解析添加 TXT 记录 _acme-challenge.<域名>，等待生效后回车
   # 产物：
   #   /etc/letsencrypt/live/<域名>/fullchain.pem
   #   /etc/letsencrypt/live/<域名>/privkey.pem
   ```
   `fullchain.pem` 已包含中间证书，直接作为证书文件使用。当前 web 容器占用 80/443，`--standalone` 或需要 80 端口的 `--webroot` 会失败；
   推荐使用 DNS-01（或云厂商 DNS API 插件/acme.sh 自动续签），续签后替换 `deploy/certs/` 里的文件并重新运行
   `deploy-to-host.sh`（或远端续签场景执行 `docker compose --env-file .env.production -f docker-compose.prod.yml exec web nginx -s reload` 热加载）。
3. **仅本地测试可自签（浏览器会提示警告，禁止用于生产）**
   ```bash
   openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
     -keyout privkey.pem -out fullchain.pem -subj "/CN=localhost"
   ```

验证：

```bash
curl -I http://<域名>/                     # 期望 301 Location: https://<域名>/
curl -sI https://<域名>/ | grep -i strict   # 期望包含 Strict-Transport-Security
```


```bash
# 作为 compose 的一部分整体部署（推荐）
docker compose --env-file .env.production -f docker-compose.prod.yml pull
docker compose --env-file .env.production -f docker-compose.prod.yml up -d
```

如需将前端与后端分离部署（前端走 CDN / 对象存储）：

```bash
cd web && npm install && npm run build
# 将 dist/ 上传到 OSS/S3 + CDN 加速
```

此时需保证 CDN 上 `/api` 路径能回源到 gateway，或在前端单独配置 API 域名。

## 7. 数据持久化

- **PostgreSQL**：挂载卷 `postgres-data`（自动持久化到 Docker volume）
- **识别服务存储**：挂载卷 `recognition-data`（本地存储模式）

若切换到 S3 对象存储，将 `STORAGE_ROOT` 本地存储替换为 `S3Storage` 的 endpoint 配置即可（见主 README「文件存储」章节）。

## 8. 生产环境建议清单

- [ ] 修改 PostgreSQL 密码（`.env` 的 `POSTGRES_PASSWORD`）
- [ ] 配置阿里云密钥（若使用 `aliyun` provider）
- [ ] 设置 `LOG_DEV=false`
- [x] 全站 HTTPS：`web/nginx.conf` 已启用 443 TLS + HSTS，80 强制跳转 HTTPS；部署机只需放置证书（见「HTTPS / TLS 证书」）
- [ ] 按需开启观测栈并配置告警通知渠道（`--profile observability` + `deploy/grafana/provisioning/alerting/contact-points.yml`）
- [ ] 配置 PostgreSQL 备份策略（见 `scripts/db-migration/backup.sh`）
- [ ] 使用 `restart: unless-stopped` 保障服务自愈（已默认配置）
