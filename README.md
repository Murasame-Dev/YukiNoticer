# YukiNoticer

基于 Go 的高性能 Webhook 接收与消息分发服务端，内置管理平面、动态 CORS 校验、多数据库支持（SQLite / MySQL / PostgreSQL）、OneBot v11 全模式通信（反向 WebSocket 服务端 / 正向 WebSocket 客户端 / HTTP Post & API）以及基于 React + Tailwind CSS v4 + shadcn/ui 的 WebUI。

## 核心特性

- **管理平面与收信端口分离/共享**：默认由主端口同时提供管理平面 (`/api/*`, WebUI)、OneBot 端点 (`/onebot/v11/*`) 与收信端点 (`/webhook/{path}`)。支持通过配置文件或 WebUI 随时关闭主端口收信，并动态启停多个仅接受 `POST /webhook/{path}` 的独立收信端口。
- **动态 CORS 校验**：支持精确域名、通配子域（如 `https://*.example.com`）与 `*`（配合 `Allow-Credentials` 自动回显请求 Origin），支持按管理平面与收信端点分别启用及严格拒绝模式（403），修改后即时热更新。
- **OneBot v11 全传输模式**：
  - 反向 WebSocket 服务端（`GET /onebot/v11/ws` 与 `/onebot/v11/ws/{id}`）
  - 正向 WebSocket 客户端（自动重连与心跳保活）
  - HTTP API 发送与 HTTP Post 事件接收（`POST /onebot/v11/http` 与 `/onebot/v11/http/{id}`，支持 HMAC-SHA1 `X-Signature` 验签）
- **多平台通知渠道总览**：统一聚合 OneBot v11 与各外部平台，支持按平台分栏浏览、总览统计与平台图标展示，并支持绑定与独立投递（无需 QQ 目标）至飞书 Feishu（`text` / `interactive` 卡片 / `post` 富文本、加签与 `@所有人`，校验返回体 `code`）、Telegram（支持自定义 API 反向代理、多 `chat_id`、`parse_mode`、话题 `message_thread_id`、静音与 `sendPhoto` 图片卡片发送，校验返回体 `ok`）、通用 Webhook（自定义 HTTP Method、Headers、签名请求头与 Go `text/template` 请求体模板，默认透传 `payload`），以及钉钉、企业微信、Discord、Bark。
- **多数据库支持（纯 Go，无需 CGO）**：开箱支持 `sqlite`（`modernc.org/sqlite`）、`mysql`（`go-sql-driver/mysql`）、`postgres`（`jackc/pgx/v5`）。
- **消息渲染与规则引擎**：支持消息模板（`{field}` 与内置 `{_code}` `{_index}` `{_time}` `{_ip}`）、字段名映射、敏感词替换（模糊/严格）以及纯 Go PNG 卡片图片渲染（`mac-light`、`material-design`、`shadcn-ui`、`terminal-dark`），支持在 WebUI「系统设置 → 基础与字体」中上传/删除 `.ttf`/`.otf`/`.ttc` 字体文件并实时预览渲染效果。
- **全后端持久化 WebUI**：站点设置、品牌 Logo、语言/提示位置偏好、工作空间、认证壁纸（含上传文件）及会话认证全部由后端数据库与磁盘持久化，不依赖浏览器本地业务缓存。
- **Passkey (WebAuthn) 与 OAuth2 / OIDC 登录**：内置无密码通行密钥登录（支持浏览器自动填充 Conditional UI、管理页新增/重命名/删除与 Signal API 同步）及 GitHub / Google / 标准 OIDC / 自定义 OAuth2 登录（含 PKCE `S256`、`state` 校验、OIDC `.well-known` 自动发现、同邮箱自动关联与账号绑定/解绑）。均支持在 `configs/config.yaml` 中预置，也可直接在 WebUI「系统设置 → 登录认证」热管理。

## 目录结构

```text
cmd/yukinoticer/       程序入口
configs/               配置示例 (config.example.yaml)
internal/config/       YAML / 环境变量 / CLI 参数加载
internal/db/           SQLite / MySQL / PostgreSQL 仓储与自动建表
internal/middleware/   动态 CORS、Cookie/Bearer 会话鉴权、滑动窗口限流
internal/onebot/       OneBot v11 WS 服务端 / WS 客户端 / HTTP Post 管理器
internal/renderer/     模板渲染、字段映射、黑名单词与纯 Go 图片卡片渲染
internal/webhook/      Webhook 校验流水线与异步 Worker Pool 分发器
internal/server/       多端口监听管理与 SPA 静态资源托管
internal/admin/        管理平面 REST API
web/                   React + Vite + Tailwind v4 + shadcn/ui 管理前端（支持 go:embed 内嵌）
scripts/start.bat       一体化启动脚本（单端口直接访问 WebUI + API）
scripts/dev.bat         前后端分离热更新联调脚本
scripts/build.bat       一键构建内嵌 WebUI 的单文件可执行程序
```

## 快速配置（配置文件优先）

所有运行参数（监听端口、数据库、存储目录、CORS、安全密钥、Prometheus 鉴权、OneBot 连接与扩展通知渠道种子）均统一通过 `configs/config.yaml` 管理，无需记忆或堆叠一堆环境变量。

- **首次启动自动生成**：若当前目录下不存在 `configs/config.yaml` 或 `config.yaml`，程序会自动将内置模板写入 `./configs/config.yaml`。
- **手动生成模板**：可执行 `yukinoticer init-config`（或指定路径 `yukinoticer init-config ./custom.yaml`，加 `--force` 覆盖）。
- **配置文件查找顺序**：`--config <path>` → 环境变量 `YUKI_CONFIG`（唯一保留的环境变量，仅用于指定配置文件路径）→ `./configs/config.yaml` → `./config.yaml`。
- 显式 CLI 参数（如 `--listen`、`--db-dsn`）仍可临时覆盖配置文件中的对应项。

示例（完整字段见 `configs/config.example.yaml`）：

```yaml
server:
  listen: "0.0.0.0:8080"
  share_webhook_on_admin: true
  webhook_ports: [] # 例如 ["0.0.0.0:8081"]

database:
  driver: "sqlite" # sqlite | mysql | postgres
  dsn: "./data/webhook.db"

security:
  master_key: ""     # 启用敏感配置 AES-256-GCM 静态加密
  metrics_token: ""  # GET /metrics Bearer Token

brand:
  site_name: "YukiNoticer"
  logo_url: ""       # 留空使用内置 /brand-logo.svg

auth:
  passkey:
    enabled: true
    rp_display_name: "YukiNoticer"
    rp_id: ""        # 留空自动取请求域名
    rp_origins: []
    user_verification: "preferred"
  oauth:
    providers: []    # 可选：启动时幂等预置 GitHub / Google / OIDC 登录渠道

channels: []         # 可选：启动时幂等初始化飞书 / Telegram / 通用 Webhook 等渠道
```

## 无需编译的调试与启动方式

1. **一体化启动（单进程直接用 WebUI，推荐）**：
   ```bat
   scripts\start.bat
   :: 可选：透传参数指定自定义配置文件
   scripts\start.bat --config configs\custom.yaml
   ```
   若尚未存在 `configs\config.yaml`，脚本会自动从 `configs\config.example.yaml` 复制生成；若尚未生成 `web\dist`，会自动构建一次，随后通过 `go run ./cmd/yukinoticer` 内嵌托管前端，按 `configs\config.yaml` 中的监听地址打开 WebUI。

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
   go run ./cmd/yukinoticer

   # 终端 2：前端开发服务器
   pnpm --dir web dev
   ```

4. **VS Code 断点调试**：直接使用仓库内置的 `.vscode/launch.json`（按 `F5` 选择 `Debug YukiNoticer (No Manual Build)`，直接读取 `configs/config.yaml`）。

5. **热重载调试**：安装 [air](https://github.com/air-verse/air) 后执行 `air` 即可按 `.air.toml` 自动监听 Go 与 YAML 变更并重启。

6. **无前端直接调试接口**：
   ```powershell
   curl http://127.0.0.1:8080/healthz
   curl -X POST "http://127.0.0.1:8081/webhook/<path>?token=<token>" `
     -H "Content-Type: application/json" `
     -d '{"title":"hello"}'
   ```

## 生产构建与测试

```powershell
# 后端测试
go test -v ./...

# 前端校验与构建
pnpm --dir web run typecheck
pnpm --dir web run audit:ui
pnpm --dir web run build

# 一键构建内嵌 WebUI 的单二进制（纯 Go，无需 CGO）
scripts\build.bat
```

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

首次启动会自动在 `./configs/config.yaml` 生成默认配置（也可参考 `docker-compose.example.yml` 使用 Compose 部署）。如需修改独立收信端口、数据库、AES 加密密钥 `security.master_key` 或预置通知渠道，直接编辑 `./configs/config.yaml` 后重启容器即可。

## GitHub Actions 自动构建与发布

- **GHCR 多架构镜像**（`.github/workflows/docker-ghcr.yml`）：推送至 `main`/`master` 或 `v*` 标签时自动构建并推送 `linux/amd64` 与 `linux/arm64` 镜像至 `ghcr.io/<owner>/<repo>`；PR 中仅做构建验证不推送。
- **跨平台二进制发布**（`.github/workflows/release-binaries.yml`）：推送 `v*` 标签（或手动触发 `workflow_dispatch`）时自动执行前后端测试与构建，交叉编译并打包以下 6 个平台的纯 Go 内嵌 WebUI 二进制与 `checksums.txt`，在标签推送时自动发布 GitHub Release：
  - `linux/amd64`、`linux/arm64`（`.tar.gz`）
  - `darwin/amd64`、`darwin/arm64`（`.tar.gz`）
  - `windows/amd64`、`windows/arm64`（`.zip`）
