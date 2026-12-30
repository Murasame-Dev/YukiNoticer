# shadcn-ui-template

基于 **React 19 + TypeScript + Vite 5 + Tailwind CSS v4 + `shadcn/ui`（`radix-nova`）** 的现代控制台前端模板，内置双主题 OKLCH 语义令牌、常驻无挤压滚动条槽位、整屏圆形 View Transitions 主题切换 + 无跨层撕裂的容器内路由过渡、渐进高斯模糊认证舞台壁纸系统，以及完整的表单 / 抽屉 / 聊天 / 日志 / 成员管理示范页。

## 特性概览

- **完整组件库**：47 个 `shadcn/ui` 组件（含 `Sidebar` 图标轨动画、`Sheet` 三档宽抽屉、`Combobox` 可搜索下拉、`CodeBlock`、`MessageScroller`、`Bubble`、`Trace`、`AnimatedNumber` 等）。
- **严格 `shadcn/ui` Neutral 骨架 + 语义提醒色**：基础界面严格采用官方 `shadcn/ui` `neutral` OKLCH 令牌，同时保留 `success`、`warning`、`info`、`destructive`、`loading-bar` 与 `chart-1..5` 等醒目语义色用于状态徽标、告警提示与图表。
- **顶部页面加载条**：内置 New-API 风格的 [TopLoadingBar.tsx](src/components/layout/TopLoadingBar.tsx) 与全局控制器 [src/lib/page-loading.ts](src/lib/page-loading.ts)，自动响应路由切换与 `apiFetch` 请求，也可通过 `pageLoading.start()` / `done()` / `pulse()` / `track()` 手动驱动。
- **三模式主题切换器**：[ThemeToggle](src/components/theme-toggle.tsx) 支持鼠标悬停或键盘聚焦展开「亮色 / 暗色 / 跟随系统」三项图标菜单，单击图标按钮按 `亮色 → 暗色 → 跟随系统` 顺位切换，并保留 View Transitions 圆形扩散动画。
- **全局可点击光标反馈**：所有按钮、菜单项、开关、标签页、下拉选项与链接默认具备 `cursor: pointer` 与轻按缩放反馈（禁用态显示 `cursor: not-allowed`）。
- **流式分辨率缩放**：在 `src/index.css` 中对 `html` 使用 `clamp()` 响应式根字号，配合 Tailwind v4 的 `rem` 体系在手机、笔记本、1080p 与 2K/4K 屏幕间平滑等比缩放。
- **移动端高斯模糊悬浮底栏 + 底部上拉菜单**：[MobileBottomNav.tsx](src/components/layout/MobileBottomNav.tsx) 采用分体式设计（`h-16` 左侧毛玻璃胶囊动态显示 3~4 个高频短标题入口，右侧等高椭圆「菜单」按钮永远常驻）；点击菜单按钮从底部上拉展开复用侧边栏结构（`SidebarMenu` + `SidebarUserMenu`）的完整菜单。
- **页面内 Toast 与进度卡片**：两者均限定在页面内容区域内（顶部位置自动落在 `TopBar` 下方，手机端自动避让底部悬浮栏），支持六宫格位置配置，Toast 内置右上角关闭按钮且层级始终高于进度卡片。
- **渐进高斯模糊认证舞台**：`AuthStage` + `WallpaperBackdrop` 通过多层内联 `filter: blur(...)` + `mask-image` 实现桌面端左→右、移动端外→里渐深模糊，内置多图轮换与实时配置面板。
- **即用型通用组合组件**：
  - `PageHeader` / `StatCard`
  - `HighlightedCodeBlock`（Shiki 按需加载 + 浅/深色双主题 + 行号 + 复制）
  - `MarkdownView`（GFM Markdown + 语义化样式）
  - `SchemaFormRenderer`（JSON Schema 声明式分组表单）
  - `DetailSections`（`kv_grid` / `progress_bars` / `badge_list` / `table` / `alert`）
  - `TaskProgressCard`（悬浮异步任务进度卡片，内置 `useTaskEventSource` SSE Hook）
- **开箱即用演示模式**：默认 `VITE_AUTH_MODE=demo`，无需后端即可浏览全部页面、切换管理员/普通用户角色、创建项目空间、上传或调整登录壁纸。

## 快速开始

```powershell
pnpm install
pnpm dev
```

常用脚本：

| 命令 | 说明 |
| --- | --- |
| `pnpm dev` | 启动 Vite 开发服务器（默认 `http://localhost:5173`） |
| `pnpm build` | 执行 TypeScript 类型检查并构建 `dist/` |
| `pnpm preview` | 预览构建产物 |
| `pnpm typecheck` | 仅运行 `tsc -b` 类型检查 |
| `pnpm run audit:ui` | 运行 `shadcn/ui` 与命名规范静态审计 |
| `pnpm run cf:preview` | 构建并通过 Wrangler 在本地预览 Cloudflare 静态资源站点 |
| `pnpm run cf:deploy` | 构建并通过 Wrangler 部署 `dist/` 到 Cloudflare |

## 目录结构

```text
shadcn-ui-template/
├── .github/workflows/
│   ├── ci.yml                   # 前端构建与 UI 规范审计 CI
│   └── deploy-cloudflare.yml    # 可选的 Cloudflare 手动/自动部署工作流
├── components.json              # shadcn/ui 配置（radix-nova / lucide / Tailwind v4）
├── public/
│   ├── _headers                 # Cloudflare Pages 响应头与缓存规则
│   ├── assets/404.html          # 仅作用于 /assets/* 的 404 页（保留 SPA 回退）
│   ├── favicon.svg              # 标签页图标（shadcn/ui 风格，自动适配浅/深色）
│   └── wallpapers/              # 默认认证页壁纸
├── scripts/audit-shadcn.mjs     # 静态规则与命名残留审计脚本
├── src/
│   ├── config.ts                # 全局集中配置（品牌、图标、API 端点、导航、壁纸、演示用户）
│   ├── context/
│   │   ├── app-settings.tsx     # 站点设置、项目空间与壁纸状态（localStorage 持久化）
│   │   ├── auth.tsx             # 支持 demo / api 双模式的认证上下文
│   │   └── task-progress.tsx    # 全局异步任务进度卡片上下文
│   ├── components/
│   │   ├── ui/                  # 47 个 shadcn/ui 基础与定制组件
│   │   ├── layout/              # AppSidebar / SidebarUserMenu / TopBar / TopLoadingBar / AuthStage / WallpaperBackdrop / WallpaperSettingsPanel / TaskProgressCard
│   │   ├── common/              # PageHeader / StatCard / HighlightedCodeBlock / MarkdownView / SchemaFormRenderer / DetailSections
│   │   ├── theme-provider.tsx
│   │   └── theme-toggle.tsx
│   ├── data/mock-data.ts        # 演示数据集（接入真实后端后可替换或删除）
│   ├── hooks/                   # use-highlighted-code.ts / use-mobile.ts
│   ├── lib/                     # api.ts / clipboard.ts / format.ts / page-loading.ts / password.ts / highlighter.tsx / utils.ts / view-transition.ts
│   ├── pages/                   # Login / Setup / Dashboard / Records / ChatPlayground / ActivityLogs / ComponentsShowcase / admin/*
│   ├── types/index.ts           # 核心类型定义
│   ├── App.tsx                  # 路由与 Provider 组合入口
│   ├── main.tsx
│   └── index.css                # Tailwind v4 入口、OKLCH 令牌、滚动条槽位与 View Transitions 样式
├── .env.example
├── .node-version                # 固定 Node.js 24（供 Cloudflare Pages 构建系统读取）
├── index.html
├── package.json
├── tsconfig.json
├── vite.config.ts
└── wrangler.jsonc               # Cloudflare Workers Static Assets 配置
```

## 核心配置说明（`src/config.ts`）

所有必要的站点、导航、接口与默认值已集中收拢到 [src/config.ts](src/config.ts)：

| 导出项 | 作用 |
| --- | --- |
| `APP_CONFIG` | 站点名称、副标题、标签页图标 `favicon`、语言 `locale`、默认主题 `defaultTheme`、认证模式 `authMode`、注册开关、顶栏状态徽标、进度卡片默认位置 `taskCardPosition`、Toast 默认位置 `toastPosition`、移动端底栏容量 `mobileNav` 与顶部加载条时长 `loadingBar.routePulseMs` |
| `OVERLAY_POSITION_OPTIONS` | 进度卡片与 Toast 通用的 6 位置选项（左上 / 中上 / 右上 / 左下 / 中下 / 右下） |
| `API_ENDPOINTS` | `VITE_AUTH_MODE=api` 时使用的认证接口路径映射（`bootstrap` / `me` / `login` / `register` / `setup` / `password` / `logout`） |
| `NAV_GROUPS` / `resolveRouteTitle` | 侧边栏菜单、顶栏面包屑与 `⌘K` 快速跳转面板唯一数据源 |
| `DEFAULT_AUTH_WALLPAPERS` | 登录/初始化页默认壁纸列表、轮换策略与渐模糊强度 |
| `DEFAULT_SITE_SETTINGS` | 首次访问时的站点默认设置（自动继承 `APP_CONFIG`） |
| `STORAGE_KEYS` / `DEMO_USER` | `localStorage` 键名前缀与演示模式默认账号 |

## 快速定制

1. **修改品牌、图标、默认主题与菜单**：直接编辑 [src/config.ts](src/config.ts)（也可复制 `.env.example` 为 `.env` 覆盖 `VITE_APP_NAME`、`VITE_APP_SUBTITLE`、`VITE_AUTH_MODE`）。
2. **替换标签页图标**：替换 [public/favicon.svg](public/favicon.svg) 或修改 `APP_CONFIG.favicon`。
3. **修改主题色与圆角**：编辑 [src/index.css](src/index.css) 中的 `:root` 与 `.dark` OKLCH 变量。
4. **添加官方 `shadcn/ui` 组件**：
   ```powershell
   pnpm dlx shadcn@latest add accordion calendar
   ```
   先检查 `src/components/ui/` 是否已存在对应组件，避免覆盖已定制的 `sidebar.tsx` 与 `sheet.tsx`。

## 切换为真实后端 API 模式

1. 复制 `.env.example` 为 `.env`：
   ```env
   VITE_AUTH_MODE=api
   VITE_API_TARGET=http://127.0.0.1:8000
   ```
2. 在 [src/config.ts](src/config.ts) 的 `API_ENDPOINTS` 中按你的后端路由调整路径（默认期望返回 `{ initialized: boolean }` 或 `{ user: UserProfile }`）。
3. 壁纸配置面板 `WallpaperSettingsPanel` 提供 `onSave`、`onUpload`、`onReset` 回调，可直接对接你的文件上传与配置保存接口。
4. 异步任务卡片可直接复用 `useTaskEventSource(streamUrl)` 对接 SSE 进度流。

## 部署到 Cloudflare

仓库已内置 Cloudflare 静态资源部署所需的全部配置文件，支持三种部署方式：

### 方式一：Cloudflare 控制台关联 Git 仓库（Workers Static Assets / 默认入口，推荐）

1. 登录 Cloudflare Dashboard → **Workers & Pages** → **Create**，关联本 GitHub 仓库。
2. 构建参数配置如下：
   - **Build command**：`pnpm run build`
   - **Deploy command**：`npx wrangler deploy`（自动读取 `wrangler.jsonc` 中的 `assets.directory: "./dist"` 与 `not_found_handling: "single-page-application"`）
   - **Node.js / pnpm 版本**：构建系统会自动读取根目录 `.node-version`（`24`）与 `package.json` 中的 `packageManager`（`pnpm@11.17.0`），无需手动配置 `NODE_VERSION`。
3. （可选）在 **Settings → Variables and Secrets** 中按需添加 `VITE_APP_NAME`、`VITE_APP_SUBTITLE`、`VITE_AUTH_MODE` 等构建环境变量。

> **补充（旧版 Pages 入口）**：若通过页面底部 *Pages* 入口创建项目，构建命令填 `pnpm run build`、构建输出目录填 `dist` 即可（无需配置 Deploy command）。

### 方式二：本地 Wrangler CLI 直接部署

```powershell
# 本地模拟 Cloudflare 静态资源环境预览
pnpm run cf:preview

# 构建并部署 dist/（自动读取 wrangler.jsonc）
pnpm run cf:deploy
```

### 方式三：GitHub Actions 部署（可选）

仓库已提供 [.github/workflows/deploy-cloudflare.yml](.github/workflows/deploy-cloudflare.yml)（默认仅 `workflow_dispatch` 手动触发，避免未配置 Secret 时推送报错）。

1. 在 GitHub 仓库 **Settings → Secrets and variables → Actions** 中配置 `CLOUDFLARE_API_TOKEN` 与 `CLOUDFLARE_ACCOUNT_ID`。
2. 在 Actions 页面手动触发 `Deploy to Cloudflare`，或取消该文件中 `push` 触发段的注释以启用推送自动部署。

### SPA 路由与缓存说明

- **SPA 回退**：`wrangler.jsonc` 中已启用 `not_found_handling: "single-page-application"`，同时不在 `dist/` 根目录放置 `404.html`（兼容旧版 Pages），前端路由自动回退到 `index.html`（HTTP 200）；缺失的静态资源通过 [public/assets/404.html](public/assets/404.html) 返回 404。
- **响应头与缓存**：[public/_headers](public/_headers) 为全站设置安全响应头，对 `/` 与 `/index.html` 使用 `no-cache`，对带哈希的 `/assets/*` 启用一年 `immutable` 缓存（避免 `Cache-Control` 规则叠加冲突）。
