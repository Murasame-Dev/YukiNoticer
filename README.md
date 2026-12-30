# YukiNoticer

基于 Go 的高性能 Webhook 接收与消息分发服务端，内置管理平面、动态 CORS 校验、多数据库支持（SQLite / MySQL / PostgreSQL）、OneBot v11 全模式通信（反向 WebSocket 服务端 / 正向 WebSocket 客户端 / HTTP Post & API）以及基于 React + Tailwind CSS v4 + shadcn/ui 的 WebUI。

## 一条命令启动

安装 Go 1.27 或更高版本。全新克隆的源码不含 Web 构建产物；若要同时使用管理页面，请先准备 Node.js 24 和 pnpm 11。在仓库根目录执行：

```bash
go run .
```

首次启动时，程序在源码目录按需安装锁定的前端依赖、构建 WebUI，再启动 API 和管理页面。首次编译可能需要联网下载依赖。打开终端显示的地址（默认 <http://localhost:8080>），首次使用 SQLite 会自动创建配置和数据库。按 `Ctrl+C` 停止。

如果没有 pnpm 或前端构建失败，Go 服务仍会启动，首页会显示构建说明。指定 `--web-dir` 或 `--web-proxy` 可跳过自动构建。**发布版二进制和 Docker 镜像已内嵌 WebUI，使用时无需 Node.js 或 pnpm。**

默认监听 `0.0.0.0:8080`。只在本机试用或端口被占用时，可用 `go run . --listen 127.0.0.1:9090`。升级已有实例请先阅读下方「从旧版升级」，不要覆盖原配置和密钥。

## 核心特性

- **管理平面与收信端口分离/共享**：默认由主端口同时提供管理平面 (`/api/*`, WebUI)、OneBot 端点 (`/onebot/v11/*`) 与收信端点 (`/webhook/{path}`)。支持通过配置文件或 WebUI 随时关闭主端口收信，并动态启停多个仅接受 `POST /webhook/{path}` 的独立收信端口。
- **动态 CORS 校验**：支持精确域名、通配子域（如 `https://*.example.com`）与 `*`（配合 `Allow-Credentials` 自动回显请求 Origin），支持按管理平面与收信端点分别启用及严格拒绝模式（403），修改后即时热更新。
- **OneBot v11 全传输模式**：
  - 反向 WebSocket 服务端（`GET /onebot/v11/ws` 与 `/onebot/v11/ws/{id}`）
  - 正向 WebSocket 客户端（自动重连与心跳保活）
  - HTTP API 发送与 HTTP Post 事件接收（`POST /onebot/v11/http` 与 `/onebot/v11/http/{id}`，支持 HMAC-SHA1 `X-Signature` 验签）
- **多平台通知渠道总览**：统一聚合 OneBot v11 与各外部平台，支持按平台分栏浏览、总览统计与平台图标展示，并支持绑定与独立投递（无需 QQ 目标）至飞书 Feishu（`text` / `interactive` 卡片 / `post` 富文本、加签与 `@所有人`，校验返回体 `code`）、Telegram（支持自定义 API 反向代理、多 `chat_id`、`parse_mode`、话题 `message_thread_id`、静音与 `sendPhoto` 图片卡片发送，校验返回体 `ok`）、通用 Webhook（自定义 HTTP Method、Headers、签名请求头与 Go `text/template` 请求体模板，默认透传 `payload`），以及钉钉、企业微信、Discord、Bark。
- **多数据库支持（纯 Go，无需 CGO）**：开箱支持 `sqlite`（`modernc.org/sqlite`）、`mysql`（`go-sql-driver/mysql`）、`postgres`（`jackc/pgx/v5`）。
- **消息渲染与规则引擎**：支持消息模板（`{field}` 与内置 `{_code}` `{_index}` `{_time}` `{_ip}`）、字段名映射、敏感词替换（模糊/严格）以及纯 Go PNG 卡片图片渲染（`mac-light`、`material-design`、`shadcn-ui`、`terminal-dark`），支持在 WebUI「系统设置 → 常规设置」中上传/删除 `.ttf`/`.otf`/`.ttc` 字体文件并实时预览渲染效果。
- **全后端持久化 WebUI**：站点设置、品牌 Logo、语言/提示位置偏好、工作空间、认证壁纸（含上传文件）及会话认证全部由后端数据库与磁盘持久化，不依赖浏览器本地业务缓存。
- **Passkey (WebAuthn) 与 OAuth2 / OIDC 登录**：内置无密码通行密钥登录（支持浏览器自动填充 Conditional UI、管理页新增/重命名/删除与 Signal API 同步）及 GitHub / Google / 标准 OIDC / 自定义 OAuth2 登录（含 PKCE `S256`、`state` 校验、OIDC `.well-known` 自动发现、同邮箱自动关联与账号绑定/解绑）。在 WebUI「系统设置 → 登录认证」中管理。

## 目录结构

```text
main.go                根目录启动入口（go run .）
cmd/yukinoticer/       保留的命令和发布入口
internal/app/          两个入口共享的启动逻辑
configs/               配置示例 (config.example.yaml)
internal/config/       部署 YAML / CLI 参数加载与旧配置兼容
internal/settings/     投递与清理策略校验、内存快照、定时清理调度
internal/db/           SQLite / MySQL / PostgreSQL 仓储与自动建表
internal/middleware/   动态 CORS、Cookie/Bearer 会话鉴权、滑动窗口限流
internal/onebot/       OneBot v11 WS 服务端 / WS 客户端 / HTTP Post 管理器
internal/renderer/     模板渲染、字段映射、黑名单词与纯 Go 图片卡片渲染
internal/webhook/      Webhook 校验流水线与异步 Worker Pool 分发器
internal/server/       多端口监听管理与 SPA 静态资源托管
internal/admin/        管理平面 REST API
web/                   React 管理前端源码和本地打包工具（构建产物不入库）
scripts/start.bat       一体化启动脚本（单端口直接访问 WebUI + API）
scripts/dev.bat         前后端分离热更新联调脚本
scripts/build.bat       一键构建内嵌 WebUI 的单文件可执行程序
```

## 快速配置：部署用 YAML，业务用 WebUI

配置文件管理监听地址、固定收信端口、数据库、目录、实例并发、网络超时、加密密钥和监控令牌。站点、登录、CORS、通知资源、投递及清理策略存储在数据库，由管理员在 WebUI 修改。

- **首次启动自动生成**：若当前目录下不存在 `configs/config.yaml` 或 `config.yaml`，程序会自动将内置模板写入 `./configs/config.yaml`。
- **手动生成模板**：可执行 `yukinoticer init-config`（或指定路径 `yukinoticer init-config ./custom.yaml`，加 `--force` 覆盖）。
- **配置文件查找顺序**：`--config <path>` → 环境变量 `YUKI_CONFIG`（唯一保留的环境变量，仅用于指定配置文件路径）→ `./configs/config.yaml` → `./config.yaml`。
- 显式 CLI 参数（如 `--listen`、`--db-dsn`）仍可临时覆盖配置文件中的对应项。

示例（完整字段见 `configs/config.example.yaml`）：

```yaml
server:
  listen: "0.0.0.0:8080"
  share_webhook_on_admin: true # 默认值；可被数据库覆盖
  force_disable_admin_webhook: false # true 时强制隔离，不允许 WebUI 开启
  webhook_ports: [] # 例如 ["0.0.0.0:8081"]

database:
  driver: "sqlite" # sqlite | mysql | postgres
  dsn: "./data/webhook.db"

security:
  master_key: ""     # 启用敏感配置 AES-256-GCM 静态加密
  metrics_token: ""  # GET /metrics Bearer Token
```

### 从旧版升级

1. 停止旧实例，备份数据库、上传目录、配置文件和原有 `security.master_key`。**第一次运行新版时使用原来的完整 YAML 和数据库，别先换成新模板。** 检查旧文件中是否有已废弃的连接、通知渠道或 OAuth 提供商，删除不希望导入的条目。
2. 先启动一个实例。每个数据库仅执行一次业务配置导入：`brand`、`cors`、`auth.passkey`、`retention`、`worker.delivery_retries`、`worker.retry_backoff_ms` 按键补缺；`onebot.connections`、`channels`、`auth.oauth.providers` 按 ID 补缺。已有值（包括空字符串和 0）与同 ID 记录不会被覆盖。导入和 `webhook_system_config` 中的 `legacy_config_migration_v1=completed` 标记在同一个事务中提交，导入失败会回滚，可修复后重启。
3. 在后台核对设置、登录及通知功能。确认后可从 YAML 移除上述业务字段及未生效的 `worker.queue_size`，保留原部署参数和主密钥。以后仅在 WebUI 或管理 API 修改业务配置；重启不会重复导入，也不会恢复后台已删除的渠道。切换到新的空库会重新初始化。旧 YAML 不会被自动重写。

### 运行策略与端口管理

- **系统设置 → 常规设置 → 当前实例的运行参数**：对照部署配置和实际生效的投递并发、数据库连接上限，查看请求体限制与默认通知超时。SQLite 固定单连接，并发数配置超过 8 时按 4 运行。
- **系统设置 → 常规设置 → 投递重试与数据清理**：通过 `GET /api/settings/system` 读取，`PATCH /api/settings/system` 按需提交变更。重试次数 0–30，仅对新建任务生效；首次退避 1–120000 毫秒，后续失败按最新策略指数退避，上限 120 秒。已经排定的下一次执行时间不变。
- 清理间隔 1–525600 分钟，保存后重新计时；启动时立即清理一次。成功任务保留 1–36500 天（默认 7 天），不会清理死信。审计日志的保留天数、最大行数可分别设为 0 关闭对应限制。手动与自动清理共用同一策略。
- **系统设置 → 监听端口**：固定 `server.webhook_ports` 只读，动态端口由数据库保存。数据库优先于 `server.share_webhook_on_admin` 默认值；显式 `--share-webhook=true/false` 锁定当前实例，不改数据库。`server.force_disable_admin_webhook: true` 强制关闭主端口收信，与 `--share-webhook=true` 同时配置会拒绝启动。独立端口仍需在容器、防火墙或反向代理中放行。
- 新生产实例请先在内网完成管理员初始化，配置 CORS 可信来源、严格校验与 Passkey 域名，再开放服务。原有 Passkey 的 RP ID 不要随意变更。加密主密钥不存入数据库，直接替换会导致原有密文无法解密。
- 在线修改对处理请求的实例生效。多实例共享数据库时尚无跨实例缓存通知，其他实例需重启以重新加载设置。

## 其他启动方式与前端开发

### 仅预览 WebUI（不需要 Go）

在仓库根目录使用 Node.js 24 和 pnpm 11：

```bash
pnpm --dir web install --frozen-lockfile  # 首次安装依赖
pnpm --dir web dev:demo
```

打开 Vite 输出的地址（默认 `http://localhost:5173`），无需初始化或登录即可查看演示看板。在 `web` 目录内也可直接执行 `pnpm dev:demo`。演示数据只保存在当前标签页内存中，刷新还原。此模式不代理后端请求，不会实际发送通知。

### 启动真实服务与联调

1. **传入参数**：原入口 `go run ./cmd/yukinoticer` 仍然可用，Windows 的 `scripts\start.bat` 也会调用根目录入口。
   ```bash
   go run . --version
   go run . --config ./configs/custom.yaml
   ```

2. **前后端热更新联调（改前端代码免重构建）**：
   ```bat
   scripts\dev.bat
   :: 可选：透传参数指定自定义配置文件
   scripts\dev.bat --config configs\custom.yaml
   ```
   也可直接双击 `scripts\dev.bat` 启动。脚本会直接读取 `configs\config.yaml` 中的 `listen` 地址作为 Vite HMR (`http://localhost:5173`) 的代理目标（代理 `/api`、`/webhook` 与 `/onebot` 含 WebSocket）。
   如希望通过 Go 端口直接代理 Vite 开发服务器，可在 `configs/config.yaml` 设置 `server.web_proxy: "http://127.0.0.1:5173"`（或传 `--web-proxy`）；如希望从磁盘目录覆盖内嵌前端，可设置 `server.web_dir: "./web/dist"`。

3. **分别启动**：
   ```powershell
   # 终端 1：Go 后端（读取 configs/config.yaml）
   go run .

   # 终端 2：前端开发服务器
   pnpm --dir web dev
   ```

4. **VS Code 断点调试**：直接使用仓库内置的 `.vscode/launch.json`（按 `F5` 选择 `Debug YukiNoticer (No Manual Build)`，直接读取 `configs/config.yaml`）。

5. **热重载调试**：安装 [air](https://github.com/air-verse/air) 后执行 `air` 即可按 `.air.toml` 自动监听 Go 与 YAML 变更并重启。

6. **无前端直接调试接口**：
   ```powershell
   curl http://127.0.0.1:8080/healthz
   curl -X POST "http://127.0.0.1:8080/webhook/<path>?token=<token>" `
     -H "Content-Type: application/json" `
     -d '{"title":"hello"}'
   ```

## 生产构建与测试

从源码生成包含 WebUI 的单文件程序时，先在本地构建前端，再编译 Go：

```powershell
pnpm --dir web install --frozen-lockfile
pnpm --dir web run audit:ui
pnpm --dir web run build
go vet ./...
go test ./...
go build -o yukinoticer .  # Windows 可用 -o yukinoticer.exe
```

`build` 会先构建 `web/dist`，再用 `web/pack.go` 生成 `web/ui.zip`，供下一次 Go 编译嵌入。**两者都只在本地或 CI 中生成，不要提交到 Git。** 修改前端源码后重新执行 `pnpm --dir web run build`，或使用 Vite 热更新。已有 `web/dist` 时可用 `go generate ./web` 单独重新打包。仅需静态网站时使用 `pnpm --dir web run build:dist`。

Windows 一键重新构建前端和 Go 二进制：`scripts\build.bat`。Docker 和发布工作流也会从前端源码重新生成内嵌资源。

## Docker / GHCR 部署

仓库内置多阶段 `Dockerfile`（前端构建 + 纯 Go 静态编译 + Alpine 运行时，支持 `linux/amd64` 与 `linux/arm64`），**无需传入一堆 `-e YUKI_*` 环境变量**，只需挂载配置与数据目录：

```bash
docker run -d \
  --name yukinoticer \
  --restart unless-stopped \
  -p 8080:8080 \
  -v $(pwd)/configs:/app/configs \
  -v $(pwd)/data:/app/data \
  -v $(pwd)/fonts:/app/fonts \
  ghcr.io/<owner>/<repo>:latest
```

首次启动会自动在 `./configs/config.yaml` 生成默认配置（也可参考 `docker-compose.example.yml`）。修改固定监听地址等部署参数后请重启容器；通知渠道等业务设置在 WebUI 中管理。

## GitHub Actions 自动构建与发布

- **GHCR 多架构镜像**（`.github/workflows/docker-ghcr.yml`）：推送至 `main`/`master` 或 `v*` 标签时自动构建并推送 `linux/amd64` 与 `linux/arm64` 镜像至 `ghcr.io/<owner>/<repo>`；PR 中仅做构建验证不推送。
- **跨平台二进制发布**（`.github/workflows/release-binaries.yml`）：推送 `v*` 标签（或手动触发 `workflow_dispatch`）时自动执行前后端测试与构建，交叉编译并打包以下 6 个平台的纯 Go 内嵌 WebUI 二进制与 `checksums.txt`，在标签推送时自动发布 GitHub Release：
  - `linux/amd64`、`linux/arm64`（`.tar.gz`）
  - `darwin/amd64`、`darwin/arm64`（`.tar.gz`）
  - `windows/amd64`、`windows/arm64`（`.zip`）
