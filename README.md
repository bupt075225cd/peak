# Peak · 中学生学习平台

Peak 是多应用平台，采用多应用架构：各应用独立域名部署、独立演进，
共用统一的用户体系与基础设施。当前包含三个应用：

- **错题本**（mistake）：拍照收录错题 → AI 识别整理 → 分类管理 → 组卷练习
- **古诗文**（poetry）：统编版初中教材古诗文可视化总览、篇目检索与 AI 智能问答（RAG 二阶段）
- **家庭资产账本**（ledger）：按月登记家庭资产与负债，查看总资产/净资产/负债率、资产组成桑基图与月度快照；
  以资产库与交易流水自动核算持仓和现金，结合行情计算每日市值、累计收益、TWR 与年化收益率
  （计算口径见 [`docs/ledger-returns.md`](docs/ledger-returns.md)），支持按资产切换累计收益曲线并下载收益图；
  交易、资金进出与分红记录可归属家庭成员，与资产条目共用同一套成员标签；
  四笔钱配置支持把资产标记为活钱/稳健/长期/固定/不标记，并录入家庭保单统一管理、按缴费频率折算每年保费；
  敏感字段信封加密存储、业务库只存不可逆伪名（见[隐私与安全](#隐私与安全家庭资产账本)）

新应用可低成本接入：在应用注册表登记 → 网关加路由前缀与受众映射 → 前端配置自己的 client_id（详见[多应用模型](#多应用模型)）。

## 架构概览

前后端分离 + 微服务（单仓库多服务 monorepo），后端 Go，前端 Vue3 + TypeScript。
多应用共享网关与用户体系，各应用业务服务与数据相互隔离。

```
  错题本应用（mistake 域名）      古诗文应用（poetry 域名）
        │ 浏览器                        │ 浏览器
        │ X-Client-Id: app-mistake      │ X-Client-Id: app-poetry
        ▼                              ▼
  ┌──────────────────────────────────────────────┐
  │              gateway（统一入口）               │
  │  JWT 鉴权 · aud 应用校验 · CORS 白名单 · 限流   │
  └───────┬──────────┬──────────┬──────────┬──────┘
          ▼          ▼          ▼          ▼
  ┌────────────┐┌──────────────┐┌──────────┐┌──────────────┐
  │question-svc││recognition-svc││poetry-svc││  user-svc    │
  │  错题/题目  ││ 识别+几何重绘  ││ 古诗文    ││ 账号/认证/    │
  │  (mistake) ││  (mistake)   ││ (poetry) ││ 应用注册表    │
  └─────┬──────┘└──────┬───────┘└────┬─────┘└──────┬───────┘
        │              │             │             │
        ▼              ▼             ▼             ▼
  PostgreSQL(GORM) S3兼容对象存储 PostgreSQL(GORM) PostgreSQL(GORM)
                   + 第三方AI                  users/app_clients
```

- **core（多应用共享层）**：gateway、user-service、web（当前统一前端，未来按应用拆分独立前端）
- **mistake 应用**：question-service + recognition-service；**poetry 应用**：poetry-service；
  **ledger 应用**：asset-service（独立密钥体系，见[隐私与安全](#隐私与安全家庭资产账本)）
- 各业务服务独立数据库（按服务拆库），仅通过 user-service 共享账号体系

## 多应用模型

各应用独立域名、独立登录态，共用一套账号（OAuth 多客户端模型）：

```
用户中心(user-service) ──┬─ 错题本    client_id: app-mistake
（账号唯一）             ├─ 古诗文    client_id: app-poetry
                        ├─ 家庭账本  client_id: app-ledger
                        └─ 新应用…   client_id: app-xxx（注册表加一条记录即可）
```

- **应用注册表**（`libs/domain.AppClient`，迁移时幂等播种默认客户端）：
  记录 client_id、名称、允许来源与启停状态；新应用接入仅需登记
- **登录隔离**：登录/注册接口要求携带 `X-Client-Id` 头（前端 axios 拦截器统一注入，
  经 `VITE_APP_CLIENT_ID` 配置），user-service 校验注册表后签发 `aud = client_id` 的 JWT；
  未注册或已停用的客户端返回 401
- **网关强校验**：按路由前缀校验令牌 `aud` 与应用匹配（`auth.audience_routes`），
  跨应用令牌返回 403「令牌不属于当前应用」；历史无 aud 令牌由
  `auth.allow_legacy_tokens` 开关控制（前端全部接入后置 false 收紧）
- **CORS 白名单**：`cors.allowed_origins` 按各应用域名精确放行（回显 Origin + Vary），
  未配置时回退 `*`（仅限本地开发）
- **免登录边界**：诗歌只读接口（篇目/统计 GET）对游客开放；各应用的写接口与
  智能对话等能力要求登录
- **部署**：应用级 profile 分组（`mistake` / `poetry`），支持全量或按应用选择部署，
  详见[生产部署](#生产部署)；未来切独立域名时仅需前端各自配置 client_id +
  nginx 双域名 + 网关收紧映射与白名单，后端零改动
- **计费预留**：未来各应用独立计费时，订单/权益按 `(app_id, user_id)` 建模，
  与应用注册表天然衔接

## 目录结构

```
peak/
├── go.work                  # Go workspace 根
├── Makefile                 # 本地开发统一入口（check/build/test/ci/watch）
├── .husky/                  # git pre-commit hook（husky 管理）
├── .github/workflows/       # CI 流水线（编译/静态检查/测试）
├── apps/                    # 微服务
│   ├── gateway/             # API 网关 (:8080)：路由/鉴权/aud 校验/CORS/限流
│   ├── question-service/    # 题目/错题服务 (:8081，mistake 应用)
│   ├── recognition-service/ # 识别服务 (:8082，mistake 应用，含内置几何渲染 internal/geom)
│   ├── poetry-service/      # 古诗文服务 (:8084，poetry 应用)
│   ├── asset-service/       # 家庭资产账本 (:8085，ledger 应用)：加密仓储/聚合/隐私接口
│   └── user-service/        # 用户服务 (:8083，core)：登录认证/用户信息/应用注册表
├── libs/                    # 公共库
│   ├── auth/                # JWT 签发解析（含 aud 应用受众）+ 登录凭证
│   ├── config/              # 配置加载（YAML + 环境变量）
│   ├── logger/              # zap 日志封装
│   ├── errors/              # 统一错误码
│   ├── http/                # HTTP 封装、中间件
│   ├── storage/             # FileStorage 接口 + LocalStorage + S3Storage(对象存储)
│   ├── domain/              # 领域模型 + GORM 迁移 + 数据库方言（含 AppClient 应用注册表、账本模型）
│   ├── security/            # 账本加密：AES-256-GCM / HKDF 派生 / HMAC 伪名与行校验
│   └── observability/       # Prometheus 指标 + OTel 追踪
├── web/                     # Vue3 统一前端（多应用页面，未来按域名拆分）
├── docs/                    # 文档：账本收益计算口径、隐私 PIA 等
└── deploy/                  # 部署配置（compose 编排、观测栈、一键部署脚本）
```

## 开发 Quick Start

### 0. 环境要求

- **Go 1.27+**（workspace 模式，`go.work` 已就绪）
- **Node.js 20+**（前端 Vue3 + Vite）
- **Docker**（可选，用于启动 PostgreSQL 基础设施）

### 1. 克隆并安装依赖

```bash
git clone <repo-url> && cd peak

# 安装前端依赖（会自动启用 git pre-commit hook，见下文）
npm install
cd web && npm install
```

> `npm install` 会通过 husky 的 `prepare` 脚本自动启用提交前静态检查，无需手动配置。

### 2. 一键安装辅助工具（可选）

```bash
make install-tools   # 安装 watchexec（文件监听）+ air（Go 热重载）
```

### 3. 日常开发工作流

项目根目录提供了 `Makefile` 统一入口，一条命令完成常用动作：

| 命令 | 作用 | 场景 |
|---|---|---|
| `make check` | 静态检查：Go vet + 前端 vue-tsc 类型检查 | 改完代码秒级反馈 |
| `make lint` | golangci-lint 逐模块检查（未安装会自动安装，与远端 CI 同版本） | 提交前代码质量检查 |
| `make build` | 编译：Go 全部模块 + 前端构建 | 确认可编译 |
| `make test` | 单元测试：前后端（含覆盖率） | 确认逻辑正确 |
| `make ci` | 一键全跑 = check + lint + build + test + 覆盖率门禁 | **提交前执行**，等价 CI |
| `make watch` | 监听 `.go/.ts/.vue`，保存即自动 check | 开发中持续反馈 |
| `make install-tools` | 安装辅助工具 | 首次环境准备 |
| `make run-sqlite` | 编译并启动基础服务 + 可选 app 服务 + 前端 Vite | 本地免 PostgreSQL 调测，重启即清空数据 |
| `make stop-sqlite` | 停止 `run-sqlite` 启动的服务并清空数据目录与日志 | 结束调测 |

```bash
# 开发中（可选，开着自动检查）
make watch

# 改完一批代码
make check

# 提交前全量验证（和 CI 结果一致）
make ci
```

### 4. 提交与推送的本地门禁（git hook）

已通过 **husky** 配置两个 hook，随代码提交，全团队一致：

| Hook | 触发时机 | 执行内容 | 失败后果 |
|---|---|---|---|
| `pre-commit` | `git commit` 前 | `make check`（Go vet + 前端类型检查，轻量） | 阻断提交 |
| `pre-push` | `git push` 前 | `make ci`（check + lint + build + test + 覆盖率门禁，等价远端 CI） | **阻断推送** |

- 提交时仅做轻量静态检查；**推送前**才跑完整 `make ci`（含覆盖率门禁），确保与远端 GitHub Actions 结果一致，避免推送后才发现失败
- 覆盖率门禁：Go 总体 70% + 逐包阈值、前端 80%（实现见 `scripts/coverage-gate.sh`）
- 紧急跳过（不推荐）：`git commit --no-verify` / `git push --no-verify`
- hook 脚本位于 `.husky/pre-commit`、`.husky/pre-push`

---

## 快速开始

### 1. 启动基础设施

```bash
docker compose up -d postgres
```

### 2. 启动后端服务

```bash
# gateway
cd apps/gateway && go run .

# question-service
cd apps/question-service && go run .

# recognition-service（默认 mock provider，无需密钥即可跑通）
cd apps/recognition-service && go run .

# poetry-service（古诗文，可选：仅开发古诗文应用时需要）
cd apps/poetry-service && go run .
```

> 依赖下载如遇网络问题，可设置代理：
> `export GOPROXY=https://goproxy.cn,direct GOSUMDB=off GOTOOLCHAIN=local`

### 3. 启动前端

```bash
cd web && npm install && npm run dev
```

访问 `https://localhost:5173`（默认自签 HTTPS，首次需手动信任证书；`WEB_HTTPS=false npm run dev` 可改用 HTTP）

## 数据库

默认 PostgreSQL 16（本地可用 SQLite 免容器调测，通过 `config.yaml` 的 `database.dialect` 切换）：

```yaml
database:
  dialect: "postgres"   # postgres / sqlite
  dsn: "host=127.0.0.1 port=5432 user=peak password=peak123456 dbname=peak sslmode=disable TimeZone=Asia/Shanghai"
```

核心表：`users`、`app_clients`（应用注册表）、`questions`、`mistakes`、`images`、
`categories`、`question_categories`、`recognition_tasks`、`poems`。

> 从 MySQL 切换到 PostgreSQL 的切流步骤、数据迁移（pgloader）与回滚方案见
> [`deploy/db-migration-runbook.md`](deploy/db-migration-runbook.md)。

### 本地 SQLite 调测（免 PostgreSQL）

不想起 PostgreSQL 时，可用 `make run-sqlite` 一键以 SQLite 空库启动服务，数据落在 `/tmp/peak-run/data/*.db`，与仓库隔离，且每次重启都重建为空库（自动清空上次测试数据）：

```bash
make run-sqlite                              # 基础服务 + 全部 app 服务 + 前端
make run-sqlite RECOGNITION_PROVIDER=mock    # 用 mock 识别，无需 API Key（推荐日常调测）
make run-sqlite SERVICES=asset               # 基础服务 + 账本服务 + 前端
make run-sqlite SERVICES="question asset"    # 基础服务 + 指定多个 app 服务 + 前端
make run-sqlite SERVICES=                    # 只启动基础服务 + 前端
make run-sqlite FRONTEND=false               # 只启动后端，不起前端
make run-sqlite HTTPS=false                  # 前端关闭 HTTPS（默认启用自签 HTTPS）
make run-sqlite SERVICES=asset               # 仅账本服务 + 前端（HTTPS 默认开启）
make stop-sqlite                             # 停止服务并清空 /tmp/peak-run/data 与日志
```

本地 HTTPS 调测：默认启用；`HTTPS=false`（或直接调用脚本时 `WEB_HTTPS=false`）可关闭。`scripts/run-web.sh` 会在 `web/certs/`（已 gitignore）
自动生成自签证书 `localhost.pem` / `localhost-key.pem`（含 `localhost` 与 `127.0.0.1` SAN），
Vite 开发服务器以 HTTPS 启动；浏览器首次访问会提示证书不受信任，手动继续即可。
前端仍通过 Vite `/api` 代理访问 `http://localhost:8080` 网关，容器内/本地微服务间保持 HTTP。

基础服务 `gateway`、`user`、`recognition` **始终编译并启动**（网关入口、登录鉴权、识别能力）；
只有 app 服务 `question`、`poetry`、`asset` 可选，`SERVICES` 只能填这三个，未指定时全部启动。
前端调测服务（Vite `:5173`，`/api` 代理到 gateway）默认一起启动，`FRONTEND=false` 可关闭；
需先安装前端依赖（`cd web && npm install`），否则启动前会直接提示。
`make stop-sqlite` 会连同前端进程一起停止。

服务端口：gateway `:8080`、question `:8081`、recognition `:8082`、user `:8083`、poetry `:8084`、asset `:8085`；
日志见 `/tmp/peak-run/*.log`。本地 `run-sqlite` 以 `LEDGER_ALLOW_DEV_KEYS=true` 启动账本服务，
使用内置开发密钥（重启后历史密文仍可解），生产必须注入真实密钥并置 false。

### 行情与资产名称来源

资产名称检索与行情价格是两套独立来源，均由 `asset-service` 配置切换，失败自动降级为最近可用数据：

| 配置项 | 取值 | 说明 |
| --- | --- | --- |
| `marketdata.symbol_source` | `eastmoney`（默认）/ `mock` | 全市场代码/名称联想；命中结果写回 `market_symbols` 作缓存（不预置数据），`mock` 只读本地缓存 |
| `marketdata.symbol_endpoint` | 空 / URL | 覆盖检索地址（内网代理或测试） |
| `marketdata.provider` | `tencent`（默认）/ `mock` | 每日不复权收盘价/净值；`tencent` 走腾讯公开 K 线，覆盖沪深/北/港/美、场内基金与债券，场外基金回退东方财富基金净值；`mock` 仅用于离线测试 |
| `marketdata.kline_endpoint` / `marketdata.fund_endpoint` | 空 / URL | 覆盖行情/基金净值地址（内网代理或测试） |
| `marketdata.timeout` | 默认 `5s` | 单次上游请求超时 |
| `marketdata.sync_at` | 默认 `21:00`（东八区） | 每日收盘后补齐最近一周行情缺口；无缺口时不请求上游，启动时若已过当日时刻会立即补一次。该时刻之前不把“今天”算作缺失，盘中不会反复请求当天数据 |

检索关键字与行情请求只包含公开证券代码/日期，由服务端发起，浏览器不直连第三方，也不携带持仓、
金额或用户标识；行情失败时收益页降级为最近可用价并提示缺失日期，不阻塞页面。环境变量对应
`MARKETDATA_SYMBOL_SOURCE`、`MARKETDATA_SYMBOL_ENDPOINT`、`MARKETDATA_PROVIDER`、
`MARKETDATA_KLINE_ENDPOINT`、`MARKETDATA_FUND_ENDPOINT`、`MARKETDATA_TIMEOUT`、
`MARKETDATA_SYNC_AT`。测试与离线环境显式设置 `MARKETDATA_PROVIDER=mock`。

## AI 识别服务（provider 可配置切换）

识别服务通过能力级接口隔离厂商，通过 `recognition.provider` 配置切换：

- `mock`：无密钥本地跑通（默认）
- `aliyun`：阿里云（通义千问-VL 多模态 + 通义万相手写擦除）
- `zhipu`：智谱开放平台（GLM 系列多模态，OpenAI 兼容接口；手写擦除暂不支持，原样返回图片）

```yaml
recognition:
  provider: "aliyun"     # mock / aliyun / zhipu
  aliyun:
    access_key_id: ""
    access_secret: ""
    dash_key: ""
    dash_model: "qwen3.8-flash"
  zhipu:
    api_key: ""                      # 或环境变量 ZHIPU_API_KEY / GLM_API_KEY
    model: "glm-5.3-flash"           # 视觉多模态模型
    endpoint: ""                     # 留空使用 https://open.bigmodel.cn/api/paas/v4/chat/completions
    max_tokens: 8192                 # GLM 默认值偏小会截断长题干转录
    reasoning_effort: "low"          # 思考强度 low/high/max；off 表示不下发该参数
```

> 说明：`glm-5.3-flash` 始终开启思考且无法关闭，默认思考强度下单次识别耗时会远超
> HTTP 超时，因此 `reasoning_effort` 默认取 `low`（实测 low 约 15s，默认强度 >180s）。

各厂商的 VLM 能力（整题解析 / OCR / 几何识别 / 文档解析 / 几何描述提取）共用同一套
OpenAI 兼容多模态对话客户端（`provider.ChatClient`）与能力集合（`provider.vlmCapabilities`），
新增厂商只需提供客户端配置并实现厂商特有能力（如阿里云的手写擦除）。

能力接口：`OCRProvider` / `FormulaProvider` / `ErasureProvider` / `GeometryProvider` / `DocumentProvider`。

### 几何重绘（AI 重绘）

识别服务支持对错题图片中的几何图形做 **AI 重绘**：VLM 直接给出各点坐标与图元结构
（坐标直出），由服务内置的 Go 渲染器（`apps/recognition-service/internal/geom`）
完成清洗、结构校验、文字避让与 SVG 生成，全程无数值求解、无跨语言调用。

```
几何子图 + 题干文本 ──► VLM 坐标直出 spec JSON ──► geom.Normalize/Validate
                                       ▲                    │
                                       └─ 结构问题清单回喂修正 ─┘（最多 max_attempts 轮）
                                                            ▼
                                     geom.RenderSVG（含文字避让）存 geometry/task_<id>.svg
```

- **渲染为纯 Go 实现**（`internal/geom`：手写 SVG 字符串、零第三方依赖、零 CGO），
  覆盖线段/直线/射线（`extend`）、多边形（可填充）、圆、圆弧、直角标记、角弧标记、
  等长标记（ticks）、平行标记（parallels）、点与字母标签、自由文字标注
- **文字避让**：点标签与文字标注自动避开线段、圆、弧与彼此，做到不压线、不重叠、不出画布；
  文字宽度用启发式字符类估算（CJK≈1em、ASCII≈0.55em），无需内嵌字体
- **结构校验替代残差判据**：校验 JSON 合法性、点引用完整性、坐标有限性、图元字段完备性，
  问题清单回喂 VLM 修正后重试（`geometry.max_attempts`，默认 3 轮）
- **题干长度一致性核对**：题干给定的数值线段长度（如 AB=2.3m、BC=2.6m）与图形做语义核对——
  同一子图内画出的线段长度比例须与题干数值比例一致、长度标注须落在对应线段旁，
  违反时回喂修正并计入 `consistent` 判定
- **题干经过点共线核对**：题干"XX恰好经过点P"（如折叠题"边C₁D₁恰好经过点A"）要求点 P
  落在线段 XX 上，图中明显偏离即回喂修正并计入 `consistent` 判定
- **题干独立输入**：角度/长度等已知量从题干文本读取，不采信示意图目测值
- **精度说明**：坐标直出方案不再做数值求解，图形度量以"比例协调、不违背题意"为准，
  不再保证数学精确（这是换取部署简单与链路缩短的明确取舍）
- **多子图**：一张原图含多个子图（图1/图2/图3）时，每个子图各自渲染一张独立 SVG
- **服务端 SVG 安全清洗**：渲染产物（含模型兜底 `svg` 字段）经白名单清洗后才落库，
  剥离 script/foreignObject/事件属性/外部引用，避免存储型 XSS
- 前端在识别结果中展示重绘 SVG（矢量缩放，走既有 files 端点）；
  `redraw_report.consistent` 表示全部子图是否通过结构校验

配置（`apps/recognition-service/config.yaml`）：

```yaml
geometry:
  enabled: true      # 启用内置几何重绘（默认 false）
  max_attempts: 3    # 结构校验失败回喂修正最大轮数
```

### 文档识别（word/pdf）

识别服务支持上传 `.docx` / `.pdf` 文档，自动提取文本与内嵌图片，并按题号拆分多道题：

- 文档解析为纯 Go 实现（无 cgo、无外部命令依赖），位于 `apps/recognition-service/internal/docparse`：
  - `.docx`：解 zip 读取 `word/document.xml` 段落文本 + `word/media/` 内嵌图片
  - `.pdf`：基于 `ledongthuc/pdf` 逐页提取文本
- 文档中的图片项交由 provider 的 OCR 能力处理（aliyun 下走通义千问-VL）
- 识别结果以 `questions` 数组返回多道题，前端可逐题确认后保存
- 上传入口：`POST /api/recognition/tasks` 的 `document` 字段（图片走 `image` 字段）
- 暂不支持旧版 `.doc`（需先转为 `.docx`）

## 文件存储（本地 → S3 兼容对象存储平滑迁移）

业务层依赖 `storage.FileStorage` 接口，通过配置切换实现：

- `LocalStorage`：本地磁盘（第一迭代默认）
- `S3Storage`：基于 AWS S3 SDK 的对象存储，通过 `Endpoint` 适配多种 S3 兼容存储：
  - **阿里云 OSS**：`Endpoint` 指向 OSS 的 S3 兼容端点
  - **AWS S3 / Ceph RGW / MinIO**：`Endpoint` 指向对应服务（MinIO 需 `PathStyle=true`）

> `S3Storage` 已通过 AWS SDK Go v2 统一实现，后续迁移到阿里云 OSS、AWS S3、MinIO 等只需修改 `Endpoint` 与 `PathStyle` 配置，无需改动代码。

### 双桶隔离与跨桶提交拷贝

recognition-service 与 question-service 各自使用一个专属桶：

- **recognition 桶**（`S3_RECOGNITION_BUCKET`，默认 `peak-recognition`）：存放 `transient/` 临时区（识别原图、重绘 SVG），由对象存储生命周期规则定期清理；
- **question 桶**（`S3_QUESTION_BUCKET`，默认 `peak-question`）：存放 `committed/` 正式区（已提交错题的配图），导出/文件访问只读本桶。

提交错题时（`transient/` → `committed/`），由 `storage.Copier` 完成跨桶拷贝：
S3 后端走对象存储**服务端 CopyObject**（数据不经过应用进程，需同一 Endpoint 下
凭证可读源桶）；本地磁盘后端回退为跨目录复制（源目录 `STORAGE_SOURCE_ROOT`）。

## 错题导出（PDF / Word）

错题列表页支持勾选导出，未勾选时导出当前筛选（学科 + 关键词）结果。

- **接口**：`POST /api/mistakes/export`，请求体 `{"ids":[1,2,3],"format":"pdf"}`（或 `docx`）；按 `X-User-Id` 过滤归属，直接返回文件流（`Content-Disposition` 带 UTF-8 文件名）。
- **PDF**：每题先渲染为位图再按 A4 排布（截图式排版，打印效果与页面一致），页面超出自动分页，单题过高时等比缩放避免跨页断裂。
- **Word**：手写最小 OOXML 生成 `.docx`，标题、元信息与题干为可编辑文本，配图以图片形式内嵌。
- **配图**：经 recognition-service 的 `GET /api/recognition/files/*key` 拉取；几何重绘产出的 SVG 在本地光栅化为 PNG；单张配图失败只跳过该图，不影响整次导出。
- **中文字体**：随二进制 `go:embed` 打包（Noto Sans SC 子集，覆盖 GB2312 与常用符号），容器内无需安装系统字体。

配置（`apps/question-service/config.yaml`）：

```yaml
recognition:
  base_url: "http://localhost:8082"   # 图片服务地址（可用 RECOGNITION_SERVICE_URL 覆盖）
export:
  max_items: 200                      # 单次导出题数上限
  max_image_width: 1200               # 配图最大像素宽度，0 表示不限制
  fetch_timeout: 10s                  # 单张配图拉取超时
  font_path: ""                       # 外部字体路径，留空使用内置字体
```

## 可观测性

两支柱（Metrics / Logs）统一 Trace ID 贯通：**指标报警 → Loki 按 trace_id 下钻日志**。
轻量部署为 4 容器（Prometheus / Loki / Alloy / Grafana，归入 observability profile 可选开启）；
链路追踪（OpenTelemetry）代码能力保留，生产编排默认关闭（部署 Tempo 即可重新启用）。

### 统一 Trace ID（前后端打通）

- 前端 axios 拦截器为每个 API 请求注入 W3C `traceparent` 头；网关反代透传（并兼容旧的 `X-Trace-Id`）
- 后端各服务经 OTel 中间件创建入口 span，日志（zap JSON）与指标维度自动携带同一 `trace_id`
- 异步识别任务经 `context.WithoutCancel` 继承触发请求的 trace，日志可按 trace_id 串联

### 指标（Prometheus，各服务 `/metrics`）

| 指标 | 说明 |
| --- | --- |
| `http_requests_total` / `http_request_duration_seconds` | QPS 与延迟分位（P50/P95/P99） |
| `go_gc_duration_seconds` / `go_goroutines` / `go_memstats_*` | Go 运行时：GC 频率/耗时、goroutine、堆内存 |
| `db_connections_*` / `db_wait_count_total` | DB 连接池与等待（池饱和告警） |
| `recognition_task_total` / `recognition_task_duration_seconds` | 识别任务成败率与端到端耗时 |
| `ai_call_total` / `ai_call_duration_seconds` | 第三方 AI（VLM）各能力调用的失败率与耗时 |
| `mistake_ops_total` | 错题创建/导出业务量 |
| `frontend_report_total` | 前端事件（PV/错误/Web Vitals） |

### 链路（OpenTelemetry，生产默认关闭）

- HTTP 入口 span（含路由模板、状态码）、GORM SQL span（`db.statement` 参数化 SQL）、AI provider client span（`ai.<operation>`）
- 配置 `tracing.endpoint`（如 Tempo 的 `tempo:4317`）启用；留空自动 no-op，本地开发与轻量生产零开销

### 日志（zap JSON → Alloy → Loki）

- 容器 stdout JSON 日志由 Alloy 采集入 Loki（`container`/`job` 标签），支持按 `trace_id` 检索
- 慢查询（`database.slow_query_threshold`，默认 200ms）以 Warn 级落日志

### 前端监控（自建轻量 SDK，`web/src/monitor`）

- **性能**：LCP / FID / CLS / TTFB（官方 `web-vitals`）
- **错误**：全局 JS 错误、Promise 未处理拒绝、静态资源加载失败（捕获阶段监听）
- **行为**：PV/UV（session 去重）、路由切换耗时、页面停留时长
- **上报**：批量（20 条或 5s）+ 采样（错误 100%、行为 10%）+ `sendBeacon`/`fetch keepalive`，页面关闭兜底 flush；端点 `POST /api/monitor/report`（网关公开端点）

### 存储与可视化（轻量观测栈，生产编排内置可选）

| 组件 | 选型理由 |
| --- | --- |
| Prometheus | 事实标准，`libs/observability` 原生对接，零迁移成本（备选 VictoriaMetrics 写入压缩更优但需换生态） |
| Loki + Alloy | 只索引标签、单机成本低（备选 ELK 全文检索强但资源占用高 3-5 倍） |
| Grafana（内置 Unified Alerting） | 统一入口 + 阈值告警求值/通知，免去独立 Alertmanager |

- **预置看板**（Grafana `:3000`，provisioning 自动导入）：全局总览、Go 运行时、数据库连接池、识别业务、前端监控
- **告警规则**（`deploy/grafana/provisioning/alerting/`）：服务宕机、5xx 率、P99 延迟、识别失败率、AI 错误率、DB 池等待、前端错误突增；通知渠道在同目录 `contact-points.yml` 配置 webhook

## 隐私与安全（家庭资产账本）

账本按「数据库被拖库、甚至应用主机沦陷都尽量识别不到个人信息主体」设计，
完整评估见 [`docs/privacy/ledger-pia.md`](docs/privacy/ledger-pia.md)。

- **信封加密**：金额、名称、备注、子类、成员名、快照载荷、交易/资金/分红记录的成员昵称快照、组合市值、资金流水金额与家庭保单（名称/保险公司/被保险人昵称/保额/缴费金额）以 AES-256-GCM 密文落库；
  `DEK = HKDF-SHA256(KEK, 每用户随机盐)`，AAD 绑定主体、行标识与字段名，防跨行重放
- **去标识化**：业务表不存 `user_id`/手机号/邮箱/姓名，只存 `owner_ref = HMAC(ID_KEY, user_id)`；
  主密钥、伪名密钥、MAC 密钥三把分离，仅存在于进程环境变量
- **完整性**：行级 HMAC 检出数据库层静默篡改、`version` 乐观锁防并发覆盖、审计日志哈希链不可无声改写
- **访问控制**：网关按用户令牌桶限流、越权统一 404、导出、导入与注销要求 5 分钟内新鲜令牌（否则 428）
- **脱敏**：日志与控制台不出现金额与成员名；金额不进 URL 与本地存储；切后台自动隐藏；下载图叠加会话伪名水印
- **合规**：首次使用需对敏感个人信息处理单独同意并留痕，支持全量导出（可携带权）、从导出 JSON 导入恢复与注销
  （7 天冷静期后可销毁密钥实现密码学删除，也支持设置中强制立即注销）
- **密钥注入**：生产 `LEDGER_MASTER_KEY` / `LEDGER_ID_KEY` / `LEDGER_MAC_KEY` 缺失、长度不符或仍为内置开发密钥时，
  asset-service 直接拒绝启动（`LEDGER_ALLOW_DEV_KEYS=false`）；轮换见 `deploy/README.md`

## 生产部署

业务镜像由 CI 自动构建并推送到**阿里云 ACR**（`docker-push` job，见下文 CI 章节），
生产编排 `docker-compose.prod.yml` 直接引用镜像仓库中的镜像，部署机**无需源码和构建环境**。

```bash
# 方式一：一键远程部署（在能 SSH 到目标主机的机器上执行）
cp deploy/.env.production.example deploy/.env.production   # 填入真实配置
./deploy/deploy-to-host.sh root@<host>        # 生产模式（全部应用）
./deploy/deploy-to-host.sh -d root@<host>     # 开发调试模式（叠加 dev.yml，
                                              # 开启超级验证码 000000 与 debug_code）
./deploy/deploy-to-host.sh -a poetry root@<host>          # 仅古诗文应用
./deploy/deploy-to-host.sh -a ledger root@<host>          # 仅家庭资产账本（需注入账本密钥）
./deploy/deploy-to-host.sh -a mistake,poetry,ledger root@<host>  # 全部应用（等价缺省）
./deploy/deploy-to-host.sh -s "poetry-service web" root@<host>  # 指定服务子集

# 方式二：手动部署（在部署机上，仓库中的 docker-compose.prod.yml + deploy/prometheus.yml）
docker compose --env-file .env.production -f docker-compose.prod.yml \
  --profile mistake --profile poetry --profile ledger pull   # 部署全部应用
docker compose --env-file .env.production -f docker-compose.prod.yml \
  --profile mistake --profile poetry --profile ledger up -d
docker compose --env-file .env.production -f docker-compose.prod.yml \
  --profile poetry up -d                           # 仅古诗文应用（core + poetry）
docker compose --env-file .env.production -f docker-compose.prod.yml \
  --profile ledger up -d                           # 仅家庭资产账本（core + asset-service）
docker compose --env-file .env.production -f docker-compose.prod.yml \
  up -d poetry-service                             # 指定单个服务（显式目标无视 profile）
```

- **应用级选择部署**：业务服务按应用分组（`mistake` = question + recognition，
  `poetry` = poetry-service，`ledger` = asset-service）；core（gateway / user-service / web 多应用共享层）
  始终启动，停用某应用 profile 不影响其他应用，网关对缺席后端的路由返回 502
- 镜像版本由 `.env.production` 的 `IMAGE_TAG` 控制（`latest` 或 commit sha，回滚即改此值重新 pull + up）
- 私有镜像仓库需先在部署机 `docker login`（见 `deploy/deploy.env.example`）
- 环境变量模板与逐项说明见 `deploy/.env.production.example`

### 识别服务存储后端（local / s3）

recognition-service（错题原图、重绘 SVG 等文件的存储位置）支持两种存储后端，
由 `STORAGE_TYPE` 环境变量切换，默认 `local`：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `STORAGE_TYPE` | `local` | 存储类型：`local`（本地磁盘）/ `s3`（S3 兼容对象存储） |
| `STORAGE_ROOT` | `./data` | local 后端根目录（STORAGE_TYPE=local 回退时使用） |
| `S3_ENDPOINT` | —（s3 时必填） | 第三方 S3 兼容服务地址，需含协议前缀（阿里云 OSS / AWS S3 / Ceph 等） |
| `S3_REGION` | `us-east-1` | 区域（OSS 用实际区域，如 cn-hangzhou） |
| `S3_ACCESS_KEY` / `S3_SECRET_KEY` | —（s3 时必填） | 访问凭证；为空时回退 SDK 默认链（实例角色等） |
| `S3_BUCKET` | `peak-recognition` | 桶名（需已在第三方服务上创建；生产编排取 `S3_RECOGNITION_BUCKET`） |
| `S3_USE_SSL` | `false` | 是否 HTTPS（endpoint 已含协议前缀时可省略） |
| `S3_PATH_STYLE` | `false` | AWS S3/OSS 用虚拟主机风格；Ceph/MinIO 等自建服务置 `true` |

双桶相关（question-service 侧）：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `S3_QUESTION_BUCKET` | `peak-question` | question-service 专属桶（`committed/` 正式区） |
| `S3_RECOGNITION_BUCKET` | `peak-recognition` | recognition-service 专属桶（`transient/` 临时区），提交拷贝的源 |
| `S3_SOURCE_BUCKET` | `peak-recognition` | question-service 配置的源桶名，须与 `S3_RECOGNITION_BUCKET` 一致 |
| `STORAGE_SOURCE_ROOT` | `./data` | local 后端回退复制的源目录（recognition-service 的数据目录） |

约定：

- **本地调试**：不注入任何变量，默认 local（`./data`），零配置可跑。
- **Docker/K8s 部署**：使用**外部第三方 S3 兼容对象存储**（不在编排内自建 MinIO），
  通过 `.env` 或部署环境注入 `S3_ENDPOINT`/`S3_RECOGNITION_BUCKET`/`S3_QUESTION_BUCKET`/
  `S3_ACCESS_KEY`/`S3_SECRET_KEY`；生产编排缺少必填变量会在启动前直接报错，避免误用本地盘。
- **跨桶权限**：question-service 需能对 recognition 桶执行读取（CopyObject 源），
  两桶须在同一 Endpoint 下（同一账号或已授权跨账号读取）。

详细部署流程（配置注入、敏感信息管理、健康检查、回滚、前端部署）见 [`deploy/README.md`](deploy/README.md)。


## 测试

推荐使用 `make` 命令统一执行前后端测试：

```bash
make test        # 前后端单元测试（含覆盖率）
make ci          # 静态检查 + lint + 编译 + 测试 + 覆盖率门禁（等价 CI）
```

也可分别执行：

```bash
# 后端（Go workspace）
go test -race -coverprofile=coverage.out -covermode=atomic peak/...

# 前端（Vitest，含覆盖率）
cd web && npm run test:cov
```

测试覆盖：

- **后端**：错误码、存储接口、题目/错题服务（SQLite 集成）、识别任务状态机（MockProvider）、文档解析（docx/pdf 提取与多题拆分）
- **前端**：API 封装层、路由、导航组件、错题录入/列表交互（Vitest + @vue/test-utils）

## 持续集成（CI）

`.github/workflows/ci.yml` 定义了五类 job，`push` 到 `main` 或提交 PR 时自动触发：

1. **Build**：Go 全模块编译
2. **Static Analysis**：`go vet` + `golangci-lint`（v2.15，逐模块）
3. **Unit Test**：Go 测试 + 覆盖率门禁（总体 ≥70%、逐包阈值）
4. **Web Unit Test**：前端类型检查 + Vitest 测试 + 覆盖率门禁（总体 ≥80%）
5. **Docker Image Build & Push**：构建 5 个业务镜像（gateway / question / recognition / user / web）；
   `push` 到 `main` 时推送到阿里云 ACR（tag 同时打 commit sha 与 `latest`），PR 事件只构建验证不推送。
   推送需要仓库 Secrets：`ALIYUN_ACR_USERNAME` / `ALIYUN_ACR_PASSWORD`

本地执行 `make ci` 即可得到与 CI 一致的结果。
