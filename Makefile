# Peak 本地开发统一入口
# 用法：
#   make check        静态检查（Go vet + 前端类型检查）
#   make build        编译（Go 全部模块 + 前端构建）
#   make test         单元测试（前后端）
#   make ci           一键全跑（等价 CI，提交前跑这个）
#   make watch        文件监听，保存即自动 check（开发中）
#   make install-tools 一键安装辅助工具（watchexec / air）

SHELL := /bin/bash
.SILENT:

# Go 网络/工具链配置，与 CI 及 README 保持一致
export GOPROXY := https://goproxy.cn,direct
export GOSUMDB := off
export GOTOOLCHAIN := local

# 编译并行度：默认压低以适配容器环境（cgroup pids 限制下，高并发编译会触发
# "runtime: failed to create new OS thread (errno=11)"）。
# 物理机无此限制时可调高：make build GO_P=16 GOMAXPROCS=16
GOMAXPROCS ?= 8
GO_P ?= 4
export GOMAXPROCS

# 前端目录
WEB := web

# 本地工具安装目录（加入 PATH 后无需 root）
GOBIN ?= $(shell go env GOPATH)/bin
# golangci-lint 版本，与 .github/workflows/ci.yml 保持一致
GOLANGCI_LINT_VERSION ?= v2.15.0
# --version 输出不带 v 前缀（如 “has version 2.15.0 built with ...”），比较时去掉
GOLANGCI_LINT_SEMVER := $(patsubst v%,%,$(GOLANGCI_LINT_VERSION))
GOLANGCI_LINT := $(GOBIN)/golangci-lint

# 本地 SQLite 调测配置
PEAK_RUN ?= /tmp/peak-run
# 基础服务：每次调测都必须编译并启动（网关 + 登录 + 识别能力）
BASE_SERVICES := gateway user recognition
# app 服务：可选，默认全部启动
APP_SERVICES := question poetry asset
# 本次启动的 app 服务（空格分隔；置空表示只起基础服务）
SERVICES ?= $(APP_SERVICES)
PEAK_BIN := $(PEAK_RUN)/bin
PEAK_DATA := $(PEAK_RUN)/data
# recognition-service 默认用 aliyun provider，可覆盖：make run-sqlite RECOGNITION_PROVIDER=mock
RECOGNITION_PROVIDER ?= zhipu
# 几何重绘开关（内置 Go 渲染器，置空禁用：make run-sqlite GEOMETRY_ENABLED=false）
GEOMETRY_ENABLED ?= true
# 认证配置：JWT 密钥网关与 user-service 须一致；超级验证码仅开发模式生效
JWT_SECRET ?= peak-dev-secret
AUTH_MASTER_CODE ?= false
# 前端调测服务（Vite）：默认随 run-sqlite 一起启动，FRONTEND=false 关闭
FRONTEND ?= true
WEB_PORT ?= 5173
# 前端 HTTPS 调测：默认使用 web/certs 下自签证书（缺失自动生成）；HTTPS=false 关闭
HTTPS ?= true

## 静态检查：Go vet + 前端 vue-tsc 类型检查
check:
	@echo "==> Go vet"
	go vet -p $(GO_P) peak/...
	@echo "==> 前端类型检查 (vue-tsc)"
	cd $(WEB) && npm run typecheck
	@echo "✓ 静态检查通过"

## 编译：Go 全部模块 + 前端构建
build:
	@echo "==> Go build (workspace)"
	go build -p $(GO_P) peak/...
	@echo "==> 前端构建 (vue-tsc + vite)"
	cd $(WEB) && npm run build
	@echo "✓ 编译通过"

## 单元测试：Go（含覆盖率）+ 前端（含覆盖率）
test:
	@echo "==> Go 测试"
	go test -p $(GO_P) -race -coverprofile=/tmp/peak-coverage.out -covermode=atomic peak/...
	@echo "==> 前端测试"
	cd $(WEB) && npm run test:cov
	@echo "✓ 测试通过"

## 覆盖率门禁：与远端 CI 一致（Go 70% + 逐包阈值、前端 80%）
coverage-gate:
	bash scripts/coverage-gate.sh

# golangci-lint 对 go.work 多模块 workspace 的 ./... 支持不完善（与远端 CI 相同原因），
# 逐个模块单独 lint；未安装或版本不符时自动用 go install 装到 $(GOBIN)。
lint:
	@if ! "$(GOLANGCI_LINT)" --version 2>/dev/null | grep -q " $(GOLANGCI_LINT_SEMVER) "; then \
		echo "==> 安装 golangci-lint $(GOLANGCI_LINT_VERSION)"; \
		GOBIN=$(GOBIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION); \
	fi
	@echo "==> golangci-lint (逐模块)"
	@set -e; for m in apps/asset-service apps/gateway apps/poetry-service apps/question-service apps/recognition-service apps/user-service \
		libs/auth libs/config libs/domain libs/errors libs/filesign libs/http libs/logger libs/observability libs/security libs/storage; do \
		$(GOLANGCI_LINT) run --timeout=5m ./$$m/... ; \
	done
	@echo "✓ golangci-lint 通过"

## 一键全跑：静态检查 + lint + 编译 + 测试 + 覆盖率门禁（推送前执行，等价远端 CI）
ci: check lint build test coverage-gate
	@echo "✓ 全部通过，可以提交"

## 一键安装辅助工具：watchexec（文件监听）+ air（Go 热重载）
install-tools:
	@echo "==> 安装 watchexec（文件监听）"
	@if command -v watchexec >/dev/null 2>&1; then \
		echo "  watchexec 已安装: $(command -v watchexec)"; \
	elif command -v brew >/dev/null 2>&1; then \
		echo "  通过 Homebrew 安装..."; brew install watchexec; \
	elif command -v cargo >/dev/null 2>&1; then \
		echo "  通过 cargo 安装..."; cargo install watchexec-cli; \
	else \
		echo "  ✗ 未找到 brew/cargo，请手动安装 watchexec"; \
		echo "    详见 https://github.com/watchexec/watchexec"; \
	fi
	@echo "==> 安装 air（Go 热重载，可选）"
	@if command -v air >/dev/null 2>&1; then \
		echo "  air 已安装: $(command -v air)"; \
	elif command -v go >/dev/null 2>&1; then \
		echo "  通过 go install 安装到 $(GOBIN)..."; \
		go install github.com/air-verse/air@latest; \
		echo "  请确保 $(GOBIN) 在 PATH 中"; \
	else \
		echo "  ✗ 未找到 go，跳过 air 安装"; \
	fi
	@echo "✓ 工具安装完成"

## 文件监听：保存即自动静态检查（开发中）
watch:
	@if ! command -v watchexec >/dev/null 2>&1; then \
		echo "✗ 未检测到 watchexec，请先执行: make install-tools"; \
		exit 1; \
	fi
	@command -v air >/dev/null 2>&1 && echo "检测到 air，可用于 Go 热重载" || true
	watchexec --restart --exts go,ts,vue -- "make check"

# 停止记录的调测进程（按 .pid 文件，不误杀编译进程）
define stop-sqlite-proc
	@for f in web poetry question recognition user asset gateway; do \
		pidf=$(PEAK_RUN)/$$f.pid; \
		if [ -f "$$pidf" ]; then \
			pid=$$(cat "$$pidf" 2>/dev/null); \
			if [ -n "$$pid" ] && kill -0 "$$pid" 2>/dev/null; then kill "$$pid" 2>/dev/null && echo "  停止 $$f (PID $$pid)"; fi; \
			rm -f "$$pidf"; \
		fi; \
	done
endef

## 本地 SQLite 调测：编译并以 sqlite 空库启动服务
## 用法：
##   make run-sqlite                              基础服务 + 全部 app 服务（默认）
##   make run-sqlite SERVICES="asset"             基础服务 + 指定 app 服务
##   make run-sqlite SERVICES="question asset"    多个 app 服务用空格分隔
##   make run-sqlite SERVICES=                    只启动基础服务
##   make run-sqlite FRONTEND=false               不启动前端调测服务
##   make run-sqlite HTTPS=false                  前端关闭 HTTPS（改用 http://localhost:5173）
##   make run-sqlite AUTH_MASTER_CODE=true        开发模式超级验证码 000000
##   make stop-sqlite                             停止全部服务并清空数据
##
## 基础服务（始终启动）：gateway user recognition
## 可选 app 服务：question poetry asset
## 前端调测服务（默认启动）：Vite :5173，依赖已安装时自动拉起
run-sqlite:
	@mkdir -p $(PEAK_BIN) $(PEAK_DATA)
	@set -eu; \
	apps="$(APP_SERVICES)"; \
	for s in $(SERVICES); do \
		case " $$apps " in *" $$s "*) continue ;; esac; \
		case " $(BASE_SERVICES) " in \
			*" $$s "*) echo "✗ $$s 是基础服务，始终启动，无需放进 SERVICES" ;; \
			*) echo "✗ 未知 app 服务: $$s" ;; \
		esac; \
		echo "  可选 app 服务: $$apps（置空则只起基础服务）"; \
		exit 1; \
	done; \
	case "$(FRONTEND)" in \
		true|1) [ -x "$(CURDIR)/$(WEB)/node_modules/.bin/vite" ] || { echo "✗ 未安装前端依赖，请先执行: cd $(WEB) && npm install"; exit 1; } ;; \
	esac
	$(stop-sqlite-proc)
	@sleep 1
	@set -eu; \
	planned="$(BASE_SERVICES) $(SERVICES)"; \
	started=""; \
	start() { \
		name=$$1; dir=$$2; bin=$$3; port=$$4; shift 4; \
		echo "==> 编译 $$name"; \
		go build -p $(GO_P) -o "$(PEAK_BIN)/$$bin" "./apps/$$dir"; \
		echo "==> 启动 $$name (:$$port)"; \
		( cd "$(CURDIR)/apps/$$dir" && exec env "$$@" nohup "$(PEAK_BIN)/$$bin" > "$(PEAK_RUN)/$$name.log" 2>&1 ) & \
		echo $$! > "$(PEAK_RUN)/$$name.pid"; \
	}; \
	for s in $$planned; do \
		case " $$started " in *" $$s "*) continue ;; esac; \
		started="$$started $$s"; \
		case $$s in \
			gateway) start gateway gateway gateway 8080 JWT_SECRET=$(JWT_SECRET) ;; \
			question) start question question-service question-service 8081 DB_DIALECT=sqlite DB_DSN=$(PEAK_DATA)/question.db STORAGE_ROOT=$(PEAK_DATA)/storage STORAGE_SOURCE_ROOT=$(PEAK_DATA)/storage ;; \
			recognition) start recognition recognition-service recognition-service 8082 DB_DIALECT=sqlite DB_DSN=$(PEAK_DATA)/recognition.db STORAGE_ROOT=$(PEAK_DATA)/storage RECOGNITION_PROVIDER=$(RECOGNITION_PROVIDER) GEOMETRY_ENABLED=$(GEOMETRY_ENABLED) ;; \
			user) start user user-service user-service 8083 DB_DIALECT=sqlite DB_DSN=$(PEAK_DATA)/user.db JWT_SECRET=$(JWT_SECRET) AUTH_MASTER_CODE=$(AUTH_MASTER_CODE) ;; \
			poetry) start poetry poetry-service poetry-service 8084 DB_DIALECT=sqlite DB_DSN=$(PEAK_DATA)/poetry.db ;; \
			asset) start asset asset-service asset-service 8085 DB_DIALECT=sqlite DB_DSN=$(PEAK_DATA)/asset.db LEDGER_ALLOW_DEV_KEYS=true ;; \
		esac; \
	done; \
	case "$(FRONTEND)" in \
		true|1) \
			echo "==> 启动 web (:$(WEB_PORT)$([ "$(HTTPS)" = "true" ] || [ "$(HTTPS)" = "1" ] && echo ", HTTPS 自签"))"; \
			( cd "$(CURDIR)" && exec env WEB_HTTPS="$(HTTPS)" bash scripts/run-web.sh "$(PEAK_RUN)/web.pid" --host 0.0.0.0 --port $(WEB_PORT) --strictPort > "$(PEAK_RUN)/web.log" 2>&1 ) & \
			;; \
	esac; \
	sleep 2; \
	echo "✓ 基础服务: $(BASE_SERVICES)"; \
	if [ -n "$(SERVICES)" ]; then echo "✓ app 服务: $(SERVICES)"; else echo "✓ 未启动 app 服务（仅基础服务）"; fi; \
	case "$(FRONTEND)" in true|1) if [ "$(HTTPS)" = "true" ] || [ "$(HTTPS)" = "1" ]; then echo "✓ 前端: https://localhost:$(WEB_PORT)（自签证书，浏览器需手动信任）"; else echo "✓ 前端: http://localhost:$(WEB_PORT)"; fi;; esac; \
	echo "  端口: gateway=:8080 question=:8081 recognition=:8082 user=:8083 poetry=:8084 asset=:8085"; \
	echo "  日志: $(PEAK_RUN)/<服务名>.log"; \
	echo "  数据库(空库): $(PEAK_DATA)/<服务名>.db"

## 停止本地 SQLite 调测服务并清空数据目录
stop-sqlite:
	@echo "==> 停止服务"
	$(stop-sqlite-proc)
	@sleep 1
	@rm -rf $(PEAK_DATA)
	@rm -f $(PEAK_RUN)/question.log $(PEAK_RUN)/recognition.log $(PEAK_RUN)/user.log $(PEAK_RUN)/poetry.log $(PEAK_RUN)/asset.log $(PEAK_RUN)/gateway.log $(PEAK_RUN)/web.log
	@echo "✓ 已停止并清空 $(PEAK_RUN)/data 与日志"

.PHONY: check lint build test coverage-gate ci watch install-tools run-sqlite stop-sqlite
