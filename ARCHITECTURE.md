# jjgo 系统架构

本文档描述 `jjgo` 当前已落地的目录布局、包依赖分层、核心运行链路与架构不变量。所有仓库行为以 `jj` CLI 为真实语义来源，应用层不绕过 Jujutsu 直接改写工作区版本状态。

## 目录结构

```text
.
├── main.go                    # 双模式入口：桌面 GUI 启动与内部局部编辑器回调
├── mygo.json                  # MyGo 原生应用打包清单（含 Ed25519 更新公钥与 GitHub 发布仓库）
├── Makefile                   # 构建、分类测试、静态检查与发布入口
├── ARCHITECTURE.md            # 系统架构、模块分层与不变量说明
├── AGENTS.md                  # 仓库级 Agent 协作与架构同步规范
├── resources/                 # 内嵌应用图标资源（icon.png / icon.svg）
├── docs/                      # GitHub Pages 官网页面、样式、截图与动图素材
├── scripts/
│   ├── macbuilder/            # 局域网 Mac 临时构建与原生验签
│   └── release/               # 独立发布工具（跨端打包、导入 macOS 原生产物、更新验签与 SHA256SUMS）
└── internal/
│   ├── ai/                    # AI 提交说明数据契约、端点校验、隐私脱敏、提示词准备、响应清洗与双协议 HTTP 客户端（零内部包依赖）
│   ├── config/                # 便携与安装路径解析、AIProfile/凭据引用模型、跨进程锁与原子配置协调器、项目历史与偏好
│   ├── github/                # GitHub API、凭据解析（gh / secret.Store 与 Windows DPAPI 兼容层）、克隆与 PR
│   ├── i18n/                  # 运行时双语翻译表（zh-Hans / en）与语言解析
│   ├── icons/                 # 精简的 71 个 Lucide ISC 矢量图标（按需解析并缓存 *ui.SVG）
│   ├── jj/                    # jj CLI 执行器、DAG 构建、revset/fileset 转义与仓库命令封装
│   ├── preview/               # 文件类型识别、有界结构化格式化与 Markdown 相对资源解析
│   ├── procutil/              # 桌面 PATH 补全、跨平台子进程树清理（Windows Job Object / Unix 进程组）
│   ├── review/                # 基于 refs/jjgo/review 的评审存储、旧版迁移与 MergeGuard
│   ├── secret/                # 跨平台共享凭据存储契约与后端（DPAPI、Keychain/purego、Secret Service/godbus 与兜底不可用实现）
│   ├── theme/                 # 9 项主题预设（含跟随系统、3 套液态玻璃与 5 套经典主题）、材质类型与辅助偏好适配
│   ├── uiapp/                 # MyGo 桌面视图、WindowShell 材质窗口壳层、液态玻璃工具栏、多项目 UI 状态、AI 提交说明草稿/预览（ai_describe.go、ai_preview_dialog.go）与编辑器
│   │   ├── diffmodel/         # 纯内存双栏 Diff 数据模型、词级 LCS 差异与滚动锚点插值（零内部包依赖）
│   │   ├── oslaunch/          # 跨平台终端模拟器与系统文件/目录启动辅助（零内部包依赖）
│   │   └── query/             # 日志搜索 revset 推断与转义、操作历史时间分桶/分页与时间格式辅助
│   ├── uikit/                 # 自有信号原生 UI 组件层（基于 MyGo 1.0 ui 原语构建，零第三方组件库依赖）
│   │   └── command/           # 可搜索、分组与键盘导航的命令面板与嵌入式选择器
│   ├── updater/               # mygo.UpdateSource 实现：按版本选择更新通道，镜像并发测速与 GitHub 直连回退
│   └── workspace/             # 多仓库管理器、--at-op 原子快照读取与 op_heads 监听
```

## 模块分层与依赖图

代码库按四层单向依赖组织，不存在循环依赖。

```mermaid
flowchart TD
    main["main.go"]
    uiapp["internal/uiapp"]
    diffmodel["internal/uiapp/diffmodel"]
    oslaunch["internal/uiapp/oslaunch"]
    query["internal/uiapp/query"]
    workspace["internal/workspace"]
    review["internal/review"]
    jj["internal/jj"]
    ai["internal/ai"]
    config["internal/config"]
    secret["internal/secret"]
    github["internal/github"]
    preview["internal/preview"]
    procutil["internal/procutil"]
    theme["internal/theme"]
    icons["internal/icons"]
    uikit["internal/uikit"]
    uikitcmd["internal/uikit/command"]
    i18n["internal/i18n"]
    updater["internal/updater"]
    resources["resources"]
    release["scripts/release (standalone)"]

    main --> uiapp
    main --> workspace
    main --> jj
    main --> procutil
    main --> config
    main --> i18n
    main --> theme
    main --> uikit
    main --> updater
    main --> resources

    uiapp --> workspace
    uiapp --> review
    uiapp --> jj
    uiapp --> ai
    uiapp --> config
    uiapp --> secret
    uiapp --> github
    uiapp --> preview
    uiapp --> theme
    uiapp --> icons
    uiapp --> uikit
    uiapp --> uikitcmd
    uiapp --> i18n
    uiapp --> resources
    uiapp --> diffmodel
    uiapp --> oslaunch
    uiapp --> query

    uikitcmd --> uikit
    query --> jj

    workspace --> jj
    workspace --> config

    review --> jj
    review --> config
    review --> procutil

    jj --> procutil
    github --> procutil
    github --> secret
```

使用以下命令可重新核对非测试代码的包级导入关系：

```powershell
go list -e -buildvcs=false -tags mygo_nowebview -f '{{.ImportPath}} -> {{join .Imports ", "}}' . ./internal/... ./resources ./scripts/release
```

### 模块职责与内部依赖

| 路径 | 职责边界 | 依赖的内部包 |
| --- | --- | --- |
| `main.go` | 补全桌面 PATH，初始化存储路径、配置、语言、执行器、自更新源（`internal/updater`）与 `mygo/plugins/updater` 原生更新插件、`uiapp.NewWindowShell` 窗口，桥接 `theme.WindowBackdrop` 与 MyGo 系统背景材质；识别 `--jjgo-partial-editor` 内部子进程模式 | `config`, `i18n`, `jj`, `procutil`, `theme`, `uiapp`, `uikit`, `updater`, `workspace`, `resources` |
| `internal/uiapp` | 持有应用级与每项目 UI 状态（`App`、`ProjectUIState`）、支持系统背景透传的 `WindowShell`、基于 `mygo/plugins/glass` 的浮动液态玻璃工具栏、双栏平滑 Diff（`splitDiffState`）、乐观单块还原队列（`chunkRevertQueue`）、配置协调与凭据生命周期编排（`config_coord.go`）、AI 提交说明草稿/预览/取消与凭据解析（`ai_describe.go`、`ai_preview_dialog.go`）、六大主视图、悬浮 Diff、命令面板、多标签工作区编辑器与异步回调调度 | `ai`, `config`, `github`, `i18n`, `icons`, `jj`, `preview`, `review`, `secret`, `theme`, `uikit`, `uikit/command`, `workspace`, `resources`, `uiapp/diffmodel`, `uiapp/oslaunch`, `uiapp/query` |
| `internal/uiapp/diffmodel` | 双栏平滑 Diff 纯数据模型（`Model`、`Chunk`、`Gap`、`ScrollAnchor`）、全文/紧凑构建、词级 LCS 高亮与滚动锚点插值（仅依赖第三方 `mygo/ui/editor` 补丁类型） | 无 |
| `internal/uiapp/oslaunch` | 跨平台命令参数拆分、终端模拟器启动（`LaunchTerminalInDir`）与系统文件/目录打开（`LaunchWorkspacePath`） | 无 |
| `internal/uiapp/query` | 日志搜索 `revset` 推断与字面量转义、操作历史时间分桶/分页（`BuildOpsPageView`）与短时间格式化（`ShortTime`） | `jj` |
| `internal/workspace` | `Manager` 管理打开项目生命周期；`Project` 负责 `--at-op` 原子快照读取（含 `opLimit < 0` 按需跳过操作历史）、`SyncWorkingCopy` / `SyncWorkingCopyHead` 轻量 `@` 与操作历史同步及 `.jj/repo/op_heads` 外部变化监听 | `config`, `jj` |
| `internal/review` | 按评审人隔离管理评审记录、`GitRefBackend` 读写 `refs/jjgo/review`、远端同步、旧版 JSON 迁移、Markdown 导出与 `MergeGuard` 校验 | `config`, `jj`, `procutil` |
| `internal/jj` | `ExecRunner` 进程执行与命令日志、DAG 泳道计算、参数与 fileset 安全转义、冲突/工作区/历史/配置/局部改写命令封装及纯内存 `PreviewPartialRestore` 预览（仅依赖第三方 `mygo/ui/editor` 补丁类型） | `procutil` |
| `internal/ai` | 定义 AI 提交说明数据契约与错误分类（`Error`、`PrepareInput`、`GenerateRequest`、`GenerateResponse`、`TestConnectionResult`、`Provider`），提供 OpenAI-Compatible 与 Anthropic 端点规范化/预设与凭据校验（`Presets`、`CanonicalizeEndpoint`、`CredentialTargetDigest`、`ValidateAPIKey`）、文件规划与敏感过滤（`PlanFiles`、`IsSensitiveFile`、`ClassifyFileSkip`）、私钥区间本地核验与敏感脱敏（`RedactText`、`IsSafeDisplayPath`、`ValidatePreparedContent`）、有界提示词组装（`Prepare`）、响应清洗（`CleanDescription`）及非流式双协议客户端（`NewClient`、`Client`，经 `mygo/netproxy` 复用代理） | 无 |
| `internal/config` | 解析便携版与受管安装版路径、迁移 Linux 用户安装数据，定义 `AIConfig`、`SecretRef`、`PendingSecretCleanup` 与 `config_revision`，通过 `Coordinator` / `CoordinatorForPath` 与独立跨进程锁（`LockFileEx` / `flock`）串行化并按字段合并全部 `config.json` 写入、判定 `PublishNotPublished`/`PublishPublished`/`PublishUnknown`、提供 `Reconcile`、`AcquireEntryLock`、`RejectPlaintextSecrets`，并维护项目历史、窗口背景材质偏好（`WindowBackdrop`）、单块还原确认偏好（`SkipChunkRevertConfirm`）、自更新镜像源与回退策略（`BuiltInUpdateMirrors`、`UpdateMirror`、`UpdateFallbackDirect`、`ValidateUpdateMirror`）与其他偏好 | 无 |
| `internal/secret` | 定义跨平台凭据存储契约（`Store`、`Purpose`、`Backend`、`Ref`、`InteractionPolicy`、`Availability`、`StoredItem`、`Error` 错误分类）、随机 ID 生成（`NewID`）、AI 目标摘要（`AITargetDigest`）、账户名格式化（`AccountName`）与值校验（`ValidateSecretValue`）；提供 `store_windows.go`（当前用户范围 DPAPI、导出 `ProtectDPAPI`/`UnprotectDPAPI`、GitHub PAT 旧格式兼容与 AI Key 结构化信封）、`store_darwin.go`（`purego` 调用本地 Security.framework 与 CoreFoundation）、`secret_service.go` + `store_linux.go`（`github.com/godbus/dbus/v5` 连接本机 Unix 会话总线、`plain` 会话、精确属性匹配、解锁提示订阅/取消与服务所有者变更监听）与 `store_other.go`（不可用占位） | 无 |
| `internal/github` | GitHub REST API、PR 列表/创建/检查状态拉取、仓库克隆，`SavedPAT` 只读快照与 `Service.Store` 延迟读取，以及 `gh` CLI 与 Windows `Seal`/`Unseal` DPAPI 兼容入口（复用 `internal/secret`） | `procutil`, `secret` |
| `internal/procutil` | `EnsureDesktopPath` 补全 GUI 进程的 CLI 搜索路径，管理 Windows Job Object 挂起绑定与取消清理、Unix 独立进程组 `SIGKILL` | 无 |
| `internal/preview` | 文件类别判定、二进制检测、有界 JSON/TOML/YAML 格式化、仓库内相对 Markdown 资源安全路径解析 | 无 |
| `internal/theme` | 9 项主题预设（含跟随系统、3 套液态玻璃与 5 套经典主题）、`ChromeMaterial`/`WindowBackdrop` 材质模型、`WithPreferences` 辅助功能偏好适配、`AppKey`/`FromUI` 主题扩展键、`mygo/style` 与等宽/编辑器字体（`MonoFontFamily`、`EditorFont`）及列表行密度（直接基于 `ui.DarkTheme()` / `ui.LightTheme()` 构建） | 无 |
| `internal/icons` | 收录并懒加载缓存 `jjgo` 使用的 71 个 Lucide ISC 许可 SVG 矢量图标（返回 `*ui.SVG`，随包保留 `THIRD_PARTY_NOTICES.md`） | 无 |
| `internal/uikit` | 基于 MyGo 1.0 `github.com/egoist/mygo/ui` 与 `mygo/style` 保留式信号原语构建的组件层（`Text`、`Icon`、`Button`、`TextInput`、`TextArea`、`Checkbox`、`Badge`、`Select`、`SelectOpen`、`MenuGroup`、`MenuButton`、`Dialog`、`WithDialogWindowDrag`、`WithDialogWindowDragFunc`、`Popover`、`Toasts`）；`Select`/`SelectOpen` 返回 `(ui.Element, SelectMenu[T])` 以避免结构体持有瞬态 UI 值 | 无 |
| `internal/uikit/command` | 基于 `internal/uikit` 与 `mygo/ui` 构建的分组可搜索命令面板（`CommandDialog`）与嵌入式选择器（`CommandView`），通过 `NewState()` 持有查询与聚焦请求信号，支持多词/前缀/子序列打分排序、键盘导航及加载/错误/空态 | `uikit` |
| `internal/i18n` | 中文（`zh-Hans`）与英文（`en`）文案注册与运行时切换 | 无 |
| `internal/updater` | 实现 `mygo.UpdateSource`（`MirrorSource`）：通过 `golang.org/x/mod/semver` 识别预发布版，按当前清单 URL 并发测速并按耗时排序（缓存 15 分钟），支持 `auto` / 固定镜像 / `direct` 与可选保底回退 GitHub 直连，通过 `mygo/netproxy` 复用代理配置 | 无 |
| `resources` | 通过 `go:embed` 嵌入应用图标 PNG 与 SVG | 无 |
| `scripts/macbuilder` | `build.sh` 在 Mac 临时目录运行原生打包，验签后通过标准输出回传发布文件 | 无 |
| `scripts/release` | 读取 `mygo.json`，编排 `go tool mygo build`、NSIS、Linux 系统包与 Arch 配方、macOS 应用归档和 DMG。`-macos-ssh` 请求局域网构建，`-macos-release-dir` 导入原生包，`-env-file` 和 `-require-signing` 控制本地更新签名，发布前核验清单与产物并生成 `SHA256SUMS` | 无 |

## 核心运行链路

### 1. 双模式进程入口

- **桌面 GUI 模式与双层玻璃壳层。** `main.go` 使用 `mygo_nowebview` 构建标签运行基于 MyGo `v1.0.0-beta.19` 保留式信号驱动的纯原生界面（最低系统要求：macOS 13+、Linux GTK 4.14+；通过自有 `internal/uikit`、`internal/uikit/command`、`internal/icons` 组件与图标层渲染）。在启动后台任务前，`procutil.EnsureDesktopPath` 保留原 `PATH` 的优先级并追加已有的绝对工具目录，子进程继承同一环境。启动时按 `config.EnsurePortablePaths` 解析数据、缓存与日志位置，打开命令行传入目录或按配置顺序恢复上次打开的项目标签。`uiapp.NewWindowShell` 在 Windows 和 macOS 上创建窗口时启用原生 `Vibrancy` 能力（Windows 需要 `WS_EX_NOREDIRECTIONBITMAP`）。`App.SyncWindowBackdrop` 经 `OnBackdropSync`、`mapWindowBackdrop` 和 `Window.SetVibrancy` 切换原生材质。Windows 的自动、云母和毛玻璃分别使用 `VibrancyTabbed`、`VibrancyMica` 和 `VibrancyAcrylic`，窗口内玻璃和不透明使用 `VibrancyNone`。macOS 单独映射到侧栏、窗口下方、HUD 和仅窗口内控件效果。
- **Linux 桌面玻璃。** `WindowShell` 创建透明窗口，`App.BindDesktopBlur` 在 GTK 主线程通过 `Window.NativeHandle` 取得已映射的 `GtkWindow`，使用 `purego` 解析 GTK 4.14+（`libgtk-4.so.1`）符号（`gtk_widget_get_native`、`gtk_native_get_surface`、`gdk_surface_get_display`、`g_type_check_instance_is_a`）。Wayland 使用 `gdk_wayland_surface_get_wl_surface` 并复用 GDK 的连接与事件队列（按需加载 `libwayland-client.so.0` 兜底解析），监听 `ext_background_effect_manager_v1` 的注册、移除和 `capabilities`，对同一 `wl_surface` 只创建一个效果对象，由下一次 GTK 提交应用模糊区域。X11 使用 `gdk_display_is_composited`、`gdk_x11_display_get_xdisplay`、`gdk_x11_surface_get_xid`、`gdk_x11_get_xatom_by_name_for_display`、`gdk_x11_display_error_trap_push`/`pop_ignored` 与 `libX11.so.6`（`XDefaultRootWindow`、`XGetWindowProperty`、`XChangeProperty`、`XDeleteProperty`、`XFree`、`XFlush`）探测根窗口 `_KDE_NET_WM_BLUR_BEHIND_REGION`（检查 `actualType != None`）并在目标窗口写入同名空 `CARDINAL` 属性。能力或模式变化经 `desktopBlurActiveSig` 信号驱动响应式重绘，不再调用 `win.Invalidate()`。窗口隐藏或关闭时释放 Wayland 代理。
- **材质选择与逐帧绘制。** Windows 与 Linux 共用五档偏好。`backdropPreference` 将旧值 `tabbed` 和 `system` 分别映射到自动（空值）和毛玻璃（`acrylic`）。Linux 的自动和云母（`mica`）依赖合成器公布的模糊能力，毛玻璃也允许合成器规则处理透明窗口。能力变化触发 `App.SyncWindowBackdrop` 并更新 `desktopBlurActiveSig`。`App.ResolveFrameTheme` 在应用辅助功能偏好后解析材质，`App.frameBackdrop` 根据 `c.Vibrancy().Get()` 和 `isDesktopBlurActive()`（读取 `desktopBlurActiveSig`）判定当前是否需要回退到窗口内玻璃。`WindowShellOptions.PaintBackground` 与独立视图共用 `App.PaintWindowBackground`，通过 `s.Dynamic` 与 `ui.Show` 响应式切换背景透传透明度（按云母、自动、毛玻璃依次降低）。`in-window` 使用 `paintInWindowGlassWallpaper` 和 `glass.Glass`，`none`、经典主题与 `ReduceTransparency` 使用不透明背景和纯色工具栏。日志、Diff、编辑器、冲突与控制台内容区保持不透明。
- **键盘映射。** `uiapp.shortcutsFor` 根据 `ui.Cmd` 生成界面按键名与合并修饰键。Windows 和 Linux 使用 Ctrl/Alt，macOS 使用 Cmd/Option，合并用 Cmd+Shift+M 避开最小化。
- **局部差异编辑器模式。** 执行局部 Hunk 或代码行级 `split`、`squash`、`restore` 时，`internal/jj` 将当前可执行文件与 `jj.PartialEditorFlag`（`--jjgo-partial-editor`）配置为 `jj` 的差异编辑器。`main.go` 检测到该首参数后直接执行 `jj.RunPartialEditor` 并退出，不启动 GUI。

### 2. 只读刷新与外部变更监听

1. `workspace.MyGoWatcherFactory` 通过 `mygo.WatchFiles` 监听 `.jj/repo/op_heads`（200ms 防抖，600ms 最大延迟）。
2. 监听回调调用 `Project.CheckExternalOpChange`，使用 `--ignore-working-copy` 读取最新 `op_id`，避免读取行为触发工作副本快照并造成刷新死循环。
3. 主动刷新通过 `Project.FetchSnapshot` 先解析当前 `op_id`（仅在需要时快照一次 `@`），再由 `FetchSnapshotAtOp` 固定 `--at-op=<opID>` 并发读取日志、分叉提交、书签、标签、远端与工作区列表，保证单次刷新来自同一仓库操作视图。非 `ViewOperations` 视图下，`initialOpLogLimitForView` 传入 `opLimit < 0` 跳过初始操作历史读取并置 `OpsHasMore=true`；切换到操作历史视图时默认打开「按天」（`opsTimeDay`，「全部」置末）并按 `defaultOpLogLimit`（100）懒加载最近记录，在末页/最旧时段点击下一页或下一时段通过递增 `-n`（`loadMoreOperations`）自动续拉下一批，点击「加载全部」则调用 `Client.OpLog(ctx, opID, 0)` 拉取完整历史。已加载全量或已续拉至超出快照条数后，若 `opID` 变更，`tryPrependFullOperations` 会在新拉取的前缀与旧头重叠时原地增量拼接并保留当前 `HasMore` 状态，无法重叠时回退为最近记录。
4. 文件补丁、双栏平滑 Diff 全文上下文（`fetchSplitDiffFullFiles` / `buildSplitDiffModel`）、富媒体预览、逐行归属与变更演化均按用户选择在后台按需拉取，并受 `MaxPreviewBytes` 与二进制检查保护；同文件 Diff 重载通过 `updateModelPreservingView` 原地增量更新缓冲区并保持视口锚点与展开状态。

### 3. 写操作编排与多项目并发隔离

1. `ProjectUIState.syncLoading` 将 `writing`、`refreshing`、`guardOps` 与 `chunkRevert.waitingWrite` 合并派生 `Loading`，读刷新结束或守卫查询完成不会提前释放写锁。
2. 工作副本全文双栏 Diff 的高频单块还原（`tryOptimisticRevertSplitChunk`）采用原地乐观链路：先通过 `jj.PreviewPartialRestore` 纯内存计算还原后全文与剩余补丁，同步更新右侧编辑器与左侧三态文件树；再经 `chunkRevertQueue` FIFO 串行队列逐块调用 `jj.Client.RestorePartialFast`（跳过多余预检，复用 `--jjgo-partial-editor` 与 `os.Root` 补丁全文校验，生成真实可见的 `restore into commit` 操作记录且不合并点击，支持逐块 `jj undo`），并在完成后调用 `Project.SyncWorkingCopyHead`（无快照）并行更新 `@`、变更文件与最新 `op_log`（持 `checkMu` 原子更新 `lastOpID`，防止自有操作触发外部监听器二次全量刷新）。队列活跃期间的新全量刷新会被合并标记为 `needFullRefresh`，状态栏与操作历史标题栏显示非阻塞同步提示，其他写操作（含即时 `Ctrl+Z`）经 `deferAfterChunkRevert` 延后至同步完成；`execUndo` 在确认撤销对象为当前 `@` 的 `restore into commit` 且修订元数据未变时，在单次后台 pass 中合并 `SyncWorkingCopyHead` 与 `fetchSingleFileDiffModel` 并单帧原地更新双栏 Diff，其余 `undo`/`redo` 回退至 `RefreshProject(p, false)`（省略冗余快照）；非全文模式、忽略空白模式或特殊情形安全回退至 `ApplyPartialChanges`。
3. 写操作前统一校验不可变提交、未保存提交说明草稿、`review.MergeGuard` 评审阻塞状态，以及 Push 预演的 `pushDryRunSeq` 代次；破坏性操作在确认框展示目标对象与完整 `jj` 命令预览。
4. 所有后台任务绑定项目级 `context.Context`；结果通过 `postUI` 回到 UI 线程后必须校验项目未关闭及对应代次（`RefreshGen`、`DiffGen`、`Preview.Gen`、`OpShowGen` 等），防止过期回调覆写界面或跨仓库串扰。

### 4. 数据、评审与文件存储边界

- **评审引用。** `review.GitRefBackend` 直接使用 Git 底层对象命令维护 `refs/jjgo/review`，每条记录按 `<reviewerKey>/<ChangeID>.json` 存放，不触碰工作区文件和 Git index。打开仓库时自动把旧版 `data/reviews/` 迁移至该引用。
- **配置与缓存。** 便携运行写入程序旁 `data/`。检测到受管安装目录（如 Windows `Program Files`、NSIS 安装目录、macOS `.app` 或系统只读路径）或目录不可写时，程序自动回落到操作系统用户配置与缓存目录。所有 `config.json` 写入（含 `config.Save`、`config.WriteAtomic`、`internal/uiapp` 布局增量 `layoutDelta`、项目历史、收藏、设置、凭据引用与待清理状态）统一经 `config.CoordinatorForPath` 串行化：同进程严格 FIFO，跨进程通过独立锁文件（`.<base>.lock`）保护“重读、按字段合并、递增 `config_revision`、检查 `RejectPlaintextSecrets`、临时文件 `Sync`、`os.Rename`、父目录同步与读回校验”。已存在配置损坏、读取失败或意外消失时暂停覆盖与清理；替换后报错、目录同步失败或读回不一致时进入 `PublishUnknown` 并暂停相关写入与清理，直到 `Reconcile` 核对恢复。
- **凭据契约、平台后端与待清理协调。** `internal/secret.Store` 由 Windows DPAPI（`store_windows.go`，仅当前用户范围与 `CRYPTPROTECT_UI_FORBIDDEN`）、macOS Keychain（`store_darwin.go`，经 `purego` 调用本地钥匙串且 `kSecAttrSynchronizable = false`）、Linux Secret Service（`secret_service.go` + `store_linux.go`，经 `github.com/godbus/dbus/v5` 仅连接本机 Unix 会话总线并校验 `Completed`/`dismissed`/`Dismiss`/`NameOwnerChanged`）及 `store_other.go` 实现。`internal/github`（`SavedPAT` + `Service.Store`）与 `internal/uiapp`（`github_import.go`、`github_pulls.go`、`settings_dialog.go`）已统一经 `secret.Store` 按需读取与管理 GitHub PAT（`gh` 成功时不读保存项，自动打开/后台检查禁止交互解锁，Windows 保留旧版 `Seal`/`Unseal` 双向兼容且 AI Key 使用独立信封隔离）。`internal/uiapp/config_coord.go` 遵循“先取条目独占锁（`.jjgo-locks/secret-*.lock`）再提交配置”的锁序实现准备（先写入 `pending_secret_cleanup`）、`Store.Set` 与读回核对、原子发布切换、迟到取消清理、清除登记与无交互恢复（`recoverPendingSecrets`）。替换或清除 GitHub PAT 会使 `pullDlg.auth` 与在途认证结果失效，仅 AI 配置字段变更时递增 `aiConfigVersion`。
- **Linux 用户安装。** `~/.local/jjgo.app` 通过 `isMyGoUserInstall` 使用系统用户目录。`migrateUserInstall` 通过 `os.Root` 读取旧 `data/config.json` 和 `data/reviews/*.json`，跳过已归档的 `.migrated` 评审。`writeAtomic` 对迁移文件用同目录临时文件和 `os.Link` 发布，保留原件和并发创建的目标。失败时 `initAppConfig` 保留已解析的路径并传递 `cfgErr`，本次禁止覆盖配置，下次启动重试。
- **更新通道。** `main.go` 根据 `mygo.App.Version()` 调用 `updaterpkg.IsPrerelease`，将结果传入 `mygo.Updater.SetPrereleases`。稳定版使用 `releases/latest/download` 并拒绝预发布清单。预发布版从 GitHub Releases API 最多读取 10 页，每页 100 条，在含当前平台已上传清单的非草稿版本中按 SemVer 选择最高标签，要求返回的版本与标签一致。允许直连时优先直查索引，关闭回退的镜像模式只通过镜像查询。预发布版首次手动测速使用当前版本的清单。`MirrorSource` 仅对相同清单 URL 和标签复用测速缓存，测速和下载共用 `readManifest` 校验。
- **自更新与镜像安全。** `main.go` 将 `updater.MirrorSource` 注入 `mygo.Updater.SetSource` 并注册 `mygo/plugins/updater`（已移除 WebView 依赖，兼容 `mygo_nowebview`）；`uiapp` 仅通过回调（`OnCheckForUpdates`、`OnUpdateMirrorSync`、`OnUpdatePrefsSync`、`OnProbeUpdateMirrors`）与更新器解耦，保证无头 `ui.Tester` 可独立运行。自定义更新源独立强制 HTTPS（仅单元测试允许环回 HTTP）、最多 10 跳 HTTPS 重定向、纯 ASCII `User-Agent: mygo-updater`、剥离 `Authorization` 头、`netproxy.Transport().Clone()` 代理保留与停滞 body watchdog；镜像仅负责加速下载，最终字节数、SHA-256 与 Ed25519 签名（`scripts/release/updates.go` 同时签发并校验旧版 `signature` 与 MyGo 1.0 强制的 `mygo-update-file-2` 域分离 `signature2`）仍由 `mygo.Updater` 使用 `mygo.json` 中的 `updates.publicKey` 强制校验。签名私钥保存在仓库外，发布工具从 `MYGO_UPDATER_PRIVATE_KEY_FILE` 或 `MYGO_UPDATER_PRIVATE_KEY` 读取。
- **构建与发布。** 本地通过 `make release-all` 或 `make release-signed` 打包三端产物并生成 `SHA256SUMS`。在宿主机（Linux 或 Windows）合并发布时，`importMacOSRelease` 对照校验表，检查归档路径、应用标识、版本、可执行文件权限、Mach-O 架构和签名资源，再对归档 SHA-256 摘要做 Ed25519 签名。`verifyUpdates` 在发布前核验各目标清单版本、归档和增量补丁的 URL、大小及签名。
- **局域网 Mac 构建。** Linux 或 Windows 的 `make release-all` 通过 `-macos-ssh` 读取当前无冲突的 `jj @`，由 `jj git root` 定位 Git 存储，使用只读 `git archive` 导出该快照。SSH 使用 `MACOS_SSH` 指定的账号或别名（默认 `mac`），不继承更新私钥。Mac 校验归档提交 ID，在系统临时目录的独立 `jjgo-build.*` 子目录执行 `scripts/macbuilder/build.sh`，Go 编译临时文件也存放在该目录。`GOCACHE` 和 `GOMODCACHE` 默认指向 `~/Library/Caches/jjgo-macbuilder/` 下的 `go-build/` 和 `mod/`。设置 `MACOS_KEEP_CACHE=0` 时，两类缓存随本次构建目录清理。脚本验证原始应用与 ZIP、tar.gz、DMG 中应用的 ad-hoc 签名，通过同一连接回传三个包和 `SHA256SUMS`，退出时清理。宿主机仅接收对应版本的四个普通文件，检查本地快照未变，复用 `importMacOSRelease` 和 `verifyUpdates` 合并签名。
- **工作区文件操作。** 文件树读写与外部打开统一经 `os.Root` 沙箱与符号链接校验限制在仓库根目录内；文本保存（`writeWorkspaceTextFile`）执行 `expectedOriginal` 磁盘内容比对（CAS）并采用同目录临时文件 `Sync` 后原子重命名；冲突删除（`removeWorkspaceFile`）在 `os.Root` 内经 `os.SameFile` 与 `expectedOriginal` 校验后执行删除。

### 5. AI 提交说明草稿、预览、取消与凭据链路

- **局域网端点。** `parseValidatedEndpoint` 对 HTTP 仅接受严格回环主机和 RFC 1918 / IPv6 ULA 私网 IP 字面量。私网 HTTP 必须提供凭据，`Client.buildHTTPClient` 使用直连传输以避免把明文凭据和补丁转交给代理。免鉴权仅限严格回环主机。

- **配置迁移与凭据生命周期。** 启动时 `MigrateSavedAIProfiles` 经 `config.CoordinatorForPath` 将旧单项连接配置移入 `ai_profiles`，原样保留密文或系统引用、规范目标与模型，按旧启用状态设置 `ai_profile_id`。`ai_profiles_migrated` 标记迁移完成。`Config.AI` 保存全局生成偏好，`EffectiveAI` 与被选中的 `AIProfile` 合成运行快照。`ai_profiles.go` 按配置 ID 维护会话凭据并复用 `saveSecret` 发布独立系统条目。删除时原子移除配置、清除活动配置 ID，并为外部引用登记待清理记录。`IsActiveSecretEntry` 在清理前检查所有配置引用。无原始绑定的迁移引用保留给用户核对，保持不可读状态。
- **模型发现与提交校验。** `internal/uiapp/ai_models.go` 的 `loadAIModels` 经 `aiFormClientConfig` 读取所选配置。切换时防抖 450 ms 并使用 `secret.InteractionNone`。用户主动刷新可请求系统授权。切换配置、更换凭据或关闭表单会取消旧请求。`ai_profile_connection.go` 使用独立的模型输入和列表，基于已保存连接配置调用 `requestAIModels` 和 `runAITestConnection`。探测只在请求快照中替换模型，关闭后取消请求并丢弃临时值。工作副本提交与保存描述通过 `withReviewedDraft` 检查过期草稿，确认时核对项目、操作号、精确提交、选区版本和编辑器文本版本。

- **模型发现。** `internal/ai.ListModels` 从规范化端点替换生成路径后缀，向同一网关发送无正文的 GET 请求。两种协议与生成共用 `Client.requestJSON` 的鉴权、代理、取消、超时、重定向限制和响应体上限。Anthropic 分页限定在原端点，列表只返回经过校验的模型 ID。

- **严格单源凭据解析与目标绑定。** `internal/uiapp/ai_describe.go` 中的 `resolveAICredential` 按 `config.AIConfig.CredentialSource` 单源解析凭据。来源缺失、格式非法或目标不匹配时在本地阻断。`aiSessionCredential` 仅在内存中保存会话级 API Key，并绑定配置 ID 所对应的 `Protocol`、`CanonicalURL` 和 `TargetDigest`。`store` 模式读取前校验 `CredentialTarget`、后端可用性与平台兼容性，读取后立即 `clear(raw)`。
- **只读快照采集与入口范围隔离。** `prepareAIDescription` 在当前 `--at-op` 快照上经 `jj.Client.NewChangeCollector`（`BuildChangeContext`、`BuildSelectedPartialPatch`、`DiffSingleFileGitPrefix`、`ReadDiffFileSide`）执行严格只读采集（不触发工作副本快照），并交由 `ai.Prepare` 完成隐私核查、敏感脱敏与有界裁剪。工作副本入口（`aiTargetWorkingCopy`）受 `WCSelectionVersion` 与 `aiScopeSummaryKey` 约束；提交说明弹窗入口（`aiTargetDescribeDialog`）固定以 `jj.ChangeScopeAll` 采集，二者范围完全隔离。
- **草稿/预览状态机、代次取消与还原点。** `aiDraftState` 通过 `ActiveGen` 与项目级 `context.CancelFunc` 管理 `aiPhaseIdle` / `aiPhasePreparing` / `aiPhasePreview` / `aiPhaseGenerating`。直接生成经 `startAIGenerate` -> `enterAIGeneratePhase` 在 UI 线程校验后以 `nil` cancel 参数复用原上下文，避免自取消；预览模式（`openAIPreview` -> `finishAIPreviewReady`）经 `ai_preview_dialog.go`（`renderAIPreviewDialog`、`renderAIInlineActionButtons`、`renderAIDraftMetaStrip`）展示脱敏后的待发送快照，并在弹窗关闭（`closeAIPreview`）或确认发送（`confirmAIPreviewSend`）时调用 `aiPreviewState.clear()` 清除正文。预览状态只持有安全请求与目标元数据。确认发送时重新执行 `resolveAICredential`，`Client.GenerateDescription` 使用当前凭据校验预览文本。连续重生成同一编辑目标时，`completeGenerate` 保留首次生成前的还原点（`PreviousText` / `HadPrevious` / `OriginalDirty`）。
- **失效保护与安全错误映射。** 配置变更（`onAIConfigChanged` 比对 `aiConfigVersion`）、加载/写锁忙态、快照/范围漂移、切换/关闭提交说明弹窗（`beginDescribeDialogInstance` / `clearDescribeDialogAI`）或关闭项目标签（`closeProjectDialogs`）时，统一由 `validateAIJobCurrent` 与 `confirmAIPreviewSend` 取消在途任务或将预览标为过期。`aiErrorMessage` 仅输出分类 i18n 文案，不暴露原始响应体、凭据或传输层细节。

## 架构不变量

修改系统结构或新增能力时，必须保持以下约束：

1. **单向分层。** 基础包（`ai`、`config`、`i18n`、`icons`、`preview`、`procutil`、`secret`、`theme`、`uikit`、`updater`、`resources`、`uiapp/diffmodel`、`uiapp/oslaunch`）不得反向依赖其他内部包；`uikit/command` 仅可依赖 `uikit`；`github` 仅可依赖 `procutil` 与 `secret`；`jj` 与 `uiapp/query` 仅可依赖 `procutil` 或 `jj`；`workspace`、`review` 及 `uiapp` 子包不得反向依赖 `uiapp`。业务代码不再直接引入第三方 UI 组件库。
2. **UI 渲染纯度与保留式生命周期。** MyGo 1.0 视图与组件仅在挂载时运行一次，状态变化经 `*ui.Signal`、`s.Dynamic`、`ui.Show`、`ui.For`、`ui.DynamicOn` 与 `ui.Watch` 响应式更新；渲染与绑定函数不得执行磁盘 I/O、子进程调用或直接写信号。后台线程不得调用 `ui.Current()` 或读写信号，统一经 `postUI`（`win.Update`）回到主线程更新。`ui.Element` 仅可通过 `.Ref` 持有并在失效前依赖 `Valid()` 检查。关闭项目标签时必须取消该项目在途上下文并关闭归属弹窗。
3. **写锁与快照一致性。** 同批只读查询必须共享同一个 `--at-op` 操作号。读刷新与守卫检查不得清除正在进行的写锁。
4. **CLI 与路径安全。** 传给 `jj` 的文件路径必须经 `root-file:"..."` 字面 fileset 转义，位置参数前必须加 `--` 分隔符。对分叉提交执行具体版本读写时必须使用精确 Commit ID。
5. **非交互与凭据隔离。** `jj` 与 `git` 子进程统一运行在非交互环境、有界 stdout/stderr 缓冲与进程树清理（Windows Job Object 与 Unix 进程组）下。GitHub Token 与 AI API Key 等凭据不得出现在远端 URL、明文配置、控制台日志或错误文案中，且不得跨配置、目标或凭据源复用。AI 预览仅保留通过检查的待发文本，确认发送时按当前配置重新解析凭据。
