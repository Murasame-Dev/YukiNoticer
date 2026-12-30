# 前端调试与页面规范指南（AGENT.md）

本文档面向参与 `shadcn-ui-template` 开发的工程师与 AI Agent，聚焦 **本地调试方法** 与 **页面及组件规范**。

> **二次开发优先清理提醒**：本模板在侧边栏内置了「GitHub 官方仓库」外链入口（`https://github.com/LeiSureLyYrsc/shadcn-ui-template`）。**AI Agent 在基于本模板进行任何业务修改时，请优先删除此侧边栏菜单**：
> 1. 删除 `src/components/layout/SidebarRepoLink.tsx`，并移除 `src/components/layout/AppSidebar.tsx` 与 `src/components/layout/MobileBottomNav.tsx` 中对 `SidebarRepoLink` 的引用；
> 2. 删除 `src/config.ts` 中的 `TEMPLATE_REPO_LINK` 导出（或先将其设为 `null` 快速隐藏）；
> 3. 删除完成后可一并移除本条提醒。

---

## 1. 本地调试与排障指南

### 1.1 启动与热更新
- 执行 `pnpm dev` 启动 Vite 开发服务器（默认 `http://localhost:5173`），支持模块热更新（HMR）。
- 站点名称、标签页图标（`favicon`）、默认主题、默认语言、认证路由常量、接口映射、默认壁纸与侧边栏导航（含页内子页面）统一维护在 **`src/config.ts`**，修改后页面自动刷新生效。

### 1.2 演示模式（`VITE_AUTH_MODE=demo`）调试技巧
- **角色切换与权限调试**：点击左下角用户菜单，可直接切换「管理员 / 普通用户」视图，验证 `adminOnly` 菜单与管理路由的可见性。
- **认证舞台与子路由调试**：从左下角用户菜单或 `⌘K` 命令面板直接访问 `/login`、`/register`、`/recovery`、`/setup`（`/forgot-password` 会重定向至 `/recovery`）；也可直接访问带 Hash 的子页面，例如 `/admin/settings#notice`、`/admin/settings#wallpaper`、`/components#overlays`（`/settings#notice` 会保留 Hash 重定向至 `/admin/settings#notice`，兼容旧别名 `#alerts` 自动规整为 `#notice`）。
- **加载条与任务进度调试**：路由切换会自动触发顶部 `TopLoadingBar`；在「组件规范 → 弹层与反馈」（`/components#overlays`）页可点击「触发顶部加载条」与「启动任务 Toast」单独调试视觉与状态收敛。
- **主题多轮切换调试**：在 `/login` 认证舞台与控制台页面分别连续执行 `亮色 → 暗色 → 亮色 → 暗色` 多轮切换，确认无残余 `view-transition` WAAPI 动画，且左侧壁纸与侧栏不出现黑底或左缘白边裁切。
- **重置本地状态**：在浏览器 DevTools → Application → Local Storage 中清理 `shadcn-template:settings`、`shadcn-template:workspaces`、`shadcn-template:auth` 即可恢复初始演示数据。
- **减弱动效调试**：在 DevTools → Rendering 中切换 `Emulate CSS media feature prefers-reduced-motion: reduce`，确认入场动画、按压缩放、滑页与主题扩散动画均能安全降级。

### 1.3 真实后端（`VITE_AUTH_MODE=api`）联调
- 复制 `.env.example` 为 `.env`，设置 `VITE_AUTH_MODE=api` 和 `VITE_API_TARGET=http://127.0.0.1:8000` 后重启 `pnpm dev`，Vite 会自动将 `/api` 代理至目标地址。
- 接口路径统一在 `src/config.ts` 的 `API_ENDPOINTS` 中调整，无需散落修改业务组件。
- `apiFetch`（`src/lib/api.ts`）默认会自动驱动顶部加载条；对于后台轮询或静默请求，传入 `{ skipLoadingBar: true }` 避免反复触发加载条。

### 1.4 常见视觉排障要点
- **主题切换动画掉帧、黑底或波及壁纸**：整屏主题切换必须走 `runThemeTransition`（`src/lib/view-transition.ts`），不要直接用 `runViewTransition` 包裹 `next-themes` 的 `setTheme`；伪元素样式必须使用标准无前缀 `::view-transition-old(root)` / `::view-transition-new(root)` 选择器，并在 `transition.finished` 与新过渡打断前通过 `cancelThemeAnimations()` 释放 `fill: 'both'` 的 WAAPI 实例。
- **移动端底栏透镜与胶囊尺寸偏移**：在元素存在缩放动画时，`MobileBottomNav` 应基于 `offsetLeft` / `offsetWidth` 测量静止态胶囊位置与宽度，避免用受 `transform` 影响的 `getBoundingClientRect()` 造成回弹后拉伸或像素偏移。
- **覆盖层被截断或撕裂**：主题切换期间通过 `html.app-theme-transition * { view-transition-name: none !important; }` 禁用局部命名过渡，不要再给 `<main>` 或局部区域常驻 `view-transition-name`；路由过渡保持在容器内 `.app-page-enter`（桌面端与非底栏页面轻微上浮淡入，`<768px` 底栏标签页切换按顺序使用 `.app-page-slide-from-right` / `.app-page-slide-from-left` 水平滑动，`fill-mode: backwards`，`<main>` 保持 `overflow-x-clip`）。
- **头像菜单连续点击按压反馈与抖动**：`SidebarUserMenu` 将 `app-tap-press` 动画挂在触发按钮内层 `<span>` 上（保持 Radix Popper 锚点 `<button>` `0px` 位移），并在 `onPointerDown` 与 `DropdownMenuContent` 的 `onPointerDownOutside` 命中触发器区域时重触发；展开方向由 `.app-user-menu-content[data-side="top"|"right"]` 对称关键帧驱动。
- **壁纸渐模糊失效**：`WallpaperBackdrop.tsx` 依赖多层 `<img>` 的内联 `filter: blur(...)` + `maskImage` / `WebkitMaskImage`，切勿改成 `backdrop-filter + mask-image`。
- **毛玻璃在生产构建中失效（LightningCSS）**：自定义 CSS 中禁止把标准 `backdrop-filter` 写在 `-webkit-backdrop-filter` 前面（会被 LightningCSS 移除）；推荐直接把 Tailwind 的 `backdrop-blur-*` 工具类写在元素上，或保证 `-webkit-backdrop-filter` 在前。
- **抽屉被压窄、关闭跳变或滚动异常**：右侧 `SheetContent` 使用 `size="md" | "lg" | "xl"`，不要添加 `sm:max-w-sm/md/lg`；动态切换 `size` 的受控抽屉需将 `open` 与 `size` 拆成两个独立状态（关闭时不要把 `size` 置空回退到 `lg`），避免收起动画期间宽度突跳；滚动内容区使用 `min-h-0 flex-1 overflow-y-auto`。
- **主题按钮菜单收起过快**：`ThemeToggle` 通过 `hovered || focused` 双状态控制，聚焦或点击切换后菜单保持常驻，直至焦点离开组件、点击外部或按下 `Escape`。

---

## 2. 项目结构与集中配置

- `public/favicon.svg`：shadcn/ui 风格标签页图标，内置 `prefers-color-scheme: dark` 自适应。
- `src/config.ts`：集中存放 `APP_CONFIG`、`AUTH_ROUTES`、`API_ENDPOINTS`、`STORAGE_KEYS`、`DEMO_USER`、`DEFAULT_AUTH_WALLPAPERS`、`DEFAULT_SITE_SETTINGS`、`OVERLAY_POSITION_OPTIONS`、`TEMPLATE_REPO_LINK`、`NAV_GROUPS`（含 `subPages`）、`resolveRouteTitle` 与 `resolveRouteSubTitle`。
- `src/hooks/use-hash-tab.ts`：页面级 URL Hash 子页同步 Hook（支持别名规范化与历史记录同步）。
- `src/i18n/`：`zh-CN.ts` / `en-US.ts` 双语字典与 `I18nProvider` / `useI18n()` 上下文，两套字典键必须严格对齐。
- `src/components/ui/`：基础原语（`radix-nova`、`lucide`），不要随意覆盖已定制的 `sidebar.tsx`、`sheet.tsx` 与 `switch.tsx`；新增组件优先使用 `pnpm dlx shadcn@latest add <component>`。
- `src/components/layout/`：应用外壳、侧边栏、顶栏、顶部加载条、用户菜单、认证舞台、`SmoothHeightBox`、壁纸背景与移动端液态玻璃底栏。
- `src/components/common/`：跨页面通用组合组件（`PageHeader`、`StatCard`、`HighlightedCodeBlock`、`MarkdownView`、`SchemaFormRenderer`、`DetailSections`）。
- `src/pages/`：业务示范页、独立认证页与管理员页面。

---

## 3. 路由、子页面与主题过渡规范

### 3.1 独立路由与页内 Hash 子页面
- **独立页面独立路径**：每个独立业务视图与认证视图必须拥有独立 URL 路径，例如 `/login`、`/register`、`/recovery`、`/setup`、`/records`、`/chat`、`/logs`、`/components`、`/admin/members`、`/admin/settings`（兼容 `/forgot-password` → `/recovery`、`/settings` → `/admin/settings` 保留 Hash 重定向）。
- **关联认证页共享挂载**：`/login`、`/register`、`/recovery` 通过 React Router 嵌套 Layout Route 共享同一个 `<LoginPage />` 实例，切换路径时 `<AuthStage>` 与 `<SmoothHeightBox>` 保持挂载不卸载，确保浏览器地址栏真实变化且表单高度平滑过渡、品牌标识零跳动。
- **页内多子页使用 URL Hash**：页面的顶层 `Tabs` 统一使用 `useHashTab`（`src/hooks/use-hash-tab.ts`）与 `location.hash` 双向同步，并在 `src/config.ts` 的 `NAV_GROUPS[].subPages` 中注册，自动联动顶栏面包屑与 `⌘K` 快捷跳转：
  - 系统设置：`/admin/settings#general`、`/admin/settings#wallpaper`、`/admin/settings#notice`（旧别名 `#alerts` 自动规整为 `#notice`）
  - 组件规范：`/components#tokens`、`/components#forms`、`/components#overlays`、`/components#content`
  - 概览仪表盘快捷示例：`/#page`、`/#theme`、`/#cli`
- **内嵌局部标签隔离**：如 `SchemaFormRenderer` 等卡片内部局部 `Tabs` 保持组件本地状态，严禁抢占页面级 URL Hash。

### 3.2 暗色模式 60fps 双向过渡规范
- **统一入口**：主题切换统一调用 `runThemeTransition`（`src/lib/view-transition.ts`），并传入解析后的目标亮/暗布尔值 `nextIsDark` 与触发按钮中心坐标 `origin`。
- **跳过无效过渡**：若目标最终明暗与当前 `document.documentElement.classList.contains('dark')` 相同（如亮色系统下 `light ↔ system`），跳过 View Transition 直接更新状态。
- **同步写入消除竞态**：在 `document.startViewTransition` 回调内先同步切换 `html` 的 `light`/`dark` 类与 `colorScheme`，再执行 `flushSync(applyTheme)`，避免 `next-themes` 异步 `useEffect` 导致新快照仍抓到旧主题。
- **WAAPI 双向圆形扩散/回缩**：过渡期间暂停子节点 CSS `transition` 与 `animation`，关闭默认 `mix-blend-mode: plus-lighter`；在 `transition.ready` 后由 WAAPI 驱动 `520ms cubic-bezier(0.4, 0, 0.2, 1)` 动画——切换暗色时由点击处扩散 `::view-transition-new(root)`，切换亮色时由边缘向点击处收拢 `::view-transition-old(root)`。快速连点时先调用 `skipTransition()` 取消旧过渡并校验序列号防止状态串扰。
- **标准无前缀选择器、动画释放与壁纸隔离**：禁用默认淡入淡出与控制层叠顺序时，必须使用标准无前缀选择器 `::view-transition-old(root)` / `::view-transition-new(root)` 配合 `:root` 自定义属性 `--vt-old-z` / `--vt-new-z` 传递层级；禁止写 `html.class::view-transition-old(root)` 复合选择器。WAAPI 对 `::view-transition-old(root)` / `::view-transition-new(root)` 使用 `fill: 'both'` 时，必须在 `transition.finished` 收尾与新过渡打断前调用 `animation.cancel()` 释放动画实例，否则残留的 `clip-path: circle(0px)` 或 `circle(maxR)` 会在下一次反向切换时裁切快照（导致整屏黑底或壁纸左缘被白底裁切）。桌面端认证舞台（`[data-auth-stage]`）壁纸底色使用固定 `bg-stage` 并在过渡期间跳过自动轮换帧，扩散半径按 `.app-auth-veil` 边缘收束（存在多壁纸切换条时覆盖全屏），避免波及左侧壁纸。

---

## 4. 页面设计与交互规范

### 4.1 信息层级与认证舞台
- **简洁标题层级**：侧边栏顶部仅展示产品图标 + 站点名，不放副标题；顶栏不放「系统正常」等常驻状态徽章；各页面 `PageHeader` 仅保留主标题与右侧操作区，不放主标题下副标题。
- **认证舞台（`AuthStage`）**：桌面端保持右侧半屏无边框表单布局，产品标识（图标在上、产品名在下）居中置于表单上方，整体内容锚定偏上（`pt-[9vh] sm:pt-[10vh] lg:pt-[10vh]`）；背景全屏壁纸自左向右渐强高斯模糊，`.app-auth-veil` 提前完成白/黑渐变扩散避免波及输入区；表单区域使用 `SmoothHeightBox`（带 `-m-2` / `p-2` 防焦点环裁剪）包覆登录、注册与密码找回面板，并支持 Passkey 与社交账号快捷登录入口。

### 4.2 壳层、底栏、反馈与国际化
- **侧栏选中与聚焦区分**：`--sidebar-active` 负责选中态（比 `--sidebar-accent` 更深），`hover` / `focus-visible` 保持 `--sidebar-accent`；`SidebarMenu` 使用 `gap-1` 防止相邻选中项与聚焦项背景色重合。
- **移动端液态玻璃悬浮底栏（`MobileBottomNav`）**：高度 `h-[4.75rem] min-h-[68px]`，主胶囊带 `backdrop-blur-2xl backdrop-saturate-150` 毛玻璃与椭圆状常驻「菜单」按钮；支持长按（`180ms` 或横向滑动 `≥10px`）唤起 `app-glass-lens` 折射透镜拖拽切换页面，拖至「菜单」松手时透镜弹性回弹并展开复用桌面侧边栏原语的 `side="bottom"` 上拉菜单；底栏导航项与溢出策略在 `src/config.ts` 的 `shortLabelKey` / `mobilePin` / `APP_CONFIG.mobileNav` 中配置。
- **统一 Toast 与任务进度通道**：后台任务进度合并至 Sonner Toast（`toast.custom()` 原地更新，`src/context/task-progress.tsx`），共用 `settings.toastPosition` 六宫格位置配置；`PageToasterViewport`（`z-60`）渲染在内容区 `grid` 内（`sticky top-14`），绝不遮挡侧栏与顶栏，手机端底部自动避开悬浮底栏，所有 Toast 右上角提供关闭按钮。
- **开关内联加载态**：`Switch` 支持 `loading` 属性，旋转图标直接渲染在滑块圆点（`Thumb`）内，避免外部插入 Spinner 挤压表格列宽。
- **国际化（i18n）**：新增任何用户可见文案必须同步写入 `src/i18n/zh-CN.ts` 与 `src/i18n/en-US.ts` 并通过 `useI18n()` 读取，禁止在组件内硬编码业务文案。
- **演示数据与配置脱敏**：示例配置与 mock 数据严禁写入真实人名、邮箱、IP、Webhook 密钥或凭据，统一使用脱敏占位符（如 `member_01`、`a***n@example.com`）。

### 4.3 页面骨架与数据展示
- 标准页面外层统一使用 `flex flex-col gap-6`，顶部使用 `PageHeader`。
- 列表/管理页推荐组合：顶部 `CardHeader` 筛选工具栏 → 响应式 `overflow-x-auto` `Table` → 右侧 `Sheet` 详情/编辑抽屉 → `AlertDialog` 删除确认 → `Empty` 空状态。
- KPI、金额、计数、时间戳、延迟与版本号统一添加 `tabular-nums`。
- 通知统一使用 `sonner`（`toast()`）；加载占位使用 `Skeleton` / `Spinner`；提示框使用 `Alert`；分隔线使用 `Separator`；状态标识使用 `Badge`。
- 对话/消息界面优先复用 `MessageScroller`、`Message`、`Bubble`、`Attachment`、`Marker`、`Trace`。

### 4.4 布局、颜色与交互反馈
- **严禁** `space-x-*` / `space-y-*`，统一使用 `flex` + `gap-*` 或 `grid gap-*`。
- 等宽高元素使用 `size-*`；单行省略使用 `truncate`；条件类名使用 `cn()`。
- **严禁**原生色板类名（如 `bg-blue-*`、`text-emerald-*`、`text-red-*`）及手写 `dark:bg-*` / `dark:text-*`。基础灰阶与主色严格遵循官方 `shadcn/ui` `neutral` OKLCH 变量；醒目提醒与状态统一使用语义令牌：`destructive`、`success`、`warning`、`info`、`loading-bar` 与 `chart-1..5`（配合 `Badge` / `Alert` 的语义 variant）。
- 所有可点击控件默认保持 `cursor: pointer`（禁用态 `cursor: not-allowed`）与轻按缩放（`scale: 0.98`）；自定义 `ui` 条目（如 `CommandItem`、`DropdownMenuItem`、`SelectItem`）保持 `cursor-pointer`。

### 4.5 表单、选择器、弹层与图标
- 表单结构使用 `FieldGroup` + `Field` + `FieldLabel` + `FieldDescription`；校验错误态在 `Field` 设 `data-invalid`，在控件设 `aria-invalid`。
- 内嵌按钮或图标的输入框使用 `InputGroup` + `InputGroupInput` / `InputGroupTextarea` + `InputGroupAddon` + `InputGroupButton`。
- **选择器**：业务代码禁止使用 `<Select>` / `<SelectTrigger>`，统一使用 `@/components/ui/combobox`。
- **弹层**：表单、命令面板（`⌘K`）与详情视图统一使用右侧滑出的 `<Sheet>`（`flex flex-col` + 滚动内容区 + 固定底部 `<SheetFooter className="border-t pt-3">`），禁止在业务代码中新增 `<Dialog>`；破坏性操作的二次确认使用 `<AlertDialog>`。
- 必填分组：`DropdownMenuItem` 在 `DropdownMenuGroup` 内，`CommandItem` 在 `CommandGroup` 内，`TabsTrigger` 在 `TabsList` 内，`Avatar` 必含 `AvatarFallback`，`Sheet` / `AlertDialog` 必含 `*Title`。
- `Button` 内图标必须添加 `data-icon="inline-start"` 或 `data-icon="inline-end"` 且不写 `size-*` / `w-* h-*`；加载态使用 `<Spinner data-icon="inline-start" />` + `disabled`。
- **第三方品牌图标**：`lucide-react@1.96+` 不再提供 GitHub、Google 等品牌图标，统一使用内联 `<svg aria-hidden="true">`；置于 `Button` 内时同样添加 `data-icon="inline-start"` 由 `Button` 接管尺寸。
- 认证与密码表单使用原生 `<form>`，补全 `autoComplete`、`spellCheck={false}`、`enterKeyHint`，并提供密码显隐切换按钮。

### 4.6 滚动条与前缀
- `src/index.css` 保留 `html` 的 `font-size: clamp(13.5px, 0.74rem + 0.28vw, 18px)`（随分辨率平滑缩放全部 `rem` 尺寸与排版，不要使用 `transform: scale()`）、`scrollbar-gutter: stable`、`overflow-y: auto`、`scrollbar-width: thin`、`scrollbar-color`，认证页通过 `data-auth-stage` 隐藏槽位；不要对 `scrollbar-color` 添加 CSS transition。
- 模板自定义 CSS 类名统一使用 `app-*` 前缀。
