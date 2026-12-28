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
│   └── release/               # 独立发布打包工具（原生构建、压缩包、NSIS、SHA256SUMS）
├── internal/
│   ├── config/                # 便携与安装路径解析、原子配置读写、项目历史与偏好
│   ├── github/                # GitHub API、凭据解析（gh / Windows DPAPI）、克隆与 PR
│   ├── i18n/                  # 运行时双语翻译表（zh-Hans / en）与语言解析
│   ├── jj/                    # jj CLI 执行器、DAG 构建、revset/fileset 转义与仓库命令封装
│   ├── preview/               # 文件类型识别、有界结构化格式化与 Markdown 相对资源解析
│   ├── procutil/              # 跨平台子进程树清理（Windows Job Object / Unix 进程组）
│   ├── review/                # 基于 refs/jjgo/review 的评审存储、旧版迁移与 MergeGuard
│   ├── theme/                 # 9 项主题预设（含跟随系统、3 套液态玻璃与 5 套经典主题）、材质类型与辅助偏好适配
│   ├── uiapp/                 # MyGo + Onevra 桌面视图、WindowShell 材质窗口壳层、液态玻璃工具栏、多项目 UI 状态与编辑器
│   │   ├── diffmodel/         # 纯内存双栏 Diff 数据模型、词级 LCS 差异与滚动锚点插值（零内部包依赖）
│   │   ├── oslaunch/          # 跨平台终端模拟器与系统文件/目录启动辅助（零内部包依赖）
│   │   └── query/             # 日志搜索 revset 推断与转义、操作历史时间分桶/分页与时间格式辅助
│   ├── updater/               # mygo.UpdateSource 实现：国内镜像并发测速优选、有序容灾与 GitHub 直连保底回退
│   └── workspace/             # 多仓库管理器、--at-op 原子快照读取与 op_heads 监听
└── test-repos/                # 本地隔离测试仓库目录（仅跟踪 go.mod）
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
    config["internal/config"]
    github["internal/github"]
    preview["internal/preview"]
    procutil["internal/procutil"]
    theme["internal/theme"]
    i18n["internal/i18n"]
    updater["internal/updater"]
    resources["resources"]
    release["scripts/release (standalone)"]

    main --> uiapp
    main --> workspace
    main --> jj
    main --> config
    main --> i18n
    main --> theme
    main --> updater
    main --> resources

    uiapp --> workspace
    uiapp --> review
    uiapp --> jj
    uiapp --> config
    uiapp --> github
    uiapp --> preview
    uiapp --> theme
    uiapp --> i18n
    uiapp --> resources
    uiapp --> diffmodel
    uiapp --> oslaunch
    uiapp --> query

    query --> jj

    workspace --> jj
    workspace --> config

    review --> jj
    review --> config
    review --> procutil

    jj --> procutil
    github --> procutil
```

使用以下命令可重新核对非测试代码的包级导入关系：

```powershell
go list -e -buildvcs=false -tags mygo_nowebview -f '{{.ImportPath}} -> {{join .Imports ", "}}' . ./internal/... ./resources ./scripts/release
```

### 模块职责与内部依赖

| 路径 | 职责边界 | 依赖的内部包 |
| --- | --- | --- |
| `main.go` | 初始化存储路径、配置、语言、执行器、自更新源（`internal/updater`）与 `mygo/plugins/updater/native` 原生更新插件、`uiapp.NewWindowShell` 窗口，桥接 `theme.WindowBackdrop` 与 MyGo 系统背景材质；识别 `--jjgo-partial-editor` 内部子进程模式 | `config`, `i18n`, `jj`, `theme`, `uiapp`, `updater`, `workspace`, `resources` |
| `internal/uiapp` | 持有应用级与每项目 UI 状态（`App`、`ProjectUIState`）、支持系统背景透传的 `WindowShell`、基于 `mygo/plugins/glass` 的浮动液态玻璃工具栏、双栏平滑 Diff（`splitDiffState`）、乐观单块还原队列（`chunkRevertQueue`）、六大主视图、悬浮 Diff、命令面板、多标签工作区编辑器与异步回调调度 | `config`, `github`, `i18n`, `jj`, `preview`, `review`, `theme`, `workspace`, `resources`, `uiapp/diffmodel`, `uiapp/oslaunch`, `uiapp/query` |
| `internal/uiapp/diffmodel` | 双栏平滑 Diff 纯数据模型（`Model`、`Chunk`、`Gap`、`ScrollAnchor`）、全文/紧凑构建、词级 LCS 高亮与滚动锚点插值（仅依赖第三方 `mygo/ui/editor` 补丁类型） | 无 |
| `internal/uiapp/oslaunch` | 跨平台命令参数拆分、终端模拟器启动（`LaunchTerminalInDir`）与系统文件/目录打开（`LaunchWorkspacePath`） | 无 |
| `internal/uiapp/query` | 日志搜索 `revset` 推断与字面量转义、操作历史时间分桶/分页（`BuildOpsPageView`）与短时间格式化（`ShortTime`） | `jj` |
| `internal/workspace` | `Manager` 管理打开项目生命周期；`Project` 负责 `--at-op` 原子快照读取（含 `opLimit < 0` 按需跳过操作历史）、`SyncWorkingCopy` / `SyncWorkingCopyHead` 轻量 `@` 与操作历史同步及 `.jj/repo/op_heads` 外部变化监听 | `config`, `jj` |
| `internal/review` | 按评审人隔离管理评审记录、`GitRefBackend` 读写 `refs/jjgo/review`、远端同步、旧版 JSON 迁移、Markdown 导出与 `MergeGuard` 校验 | `config`, `jj`, `procutil` |
| `internal/jj` | `ExecRunner` 进程执行与命令日志、DAG 泳道计算、参数与 fileset 安全转义、冲突/工作区/历史/配置/局部改写命令封装及纯内存 `PreviewPartialRestore` 预览（仅依赖第三方 `mygo/ui/editor` 补丁类型） | `procutil` |
| `internal/config` | 区分便携版与受管安装版存储目录，原子持久化 `config.json`，维护项目历史、窗口背景材质偏好（`WindowBackdrop`）、单块还原确认偏好（`SkipChunkRevertConfirm`）、自更新镜像源与回退策略（`BuiltInUpdateMirrors`、`UpdateMirror`、`UpdateFallbackDirect`、`ValidateUpdateMirror`）与其他偏好 | 无 |
| `internal/github` | GitHub REST API、PR 列表/创建/检查状态拉取、仓库克隆，以及 `gh` CLI 与 Windows DPAPI PAT 凭据隔离 | `procutil` |
| `internal/procutil` | 跨平台子进程树生命周期管理：Windows Job Object 挂起绑定与取消清理、Unix 独立进程组 `SIGKILL` | 无 |
| `internal/preview` | 文件类别判定、二进制检测、有界 JSON/TOML/YAML 格式化、仓库内相对 Markdown 资源安全路径解析 | 无 |
| `internal/theme` | 9 项主题预设（含跟随系统、3 套液态玻璃与 5 套经典主题）、`ChromeMaterial`/`WindowBackdrop` 材质模型、`WithPreferences` 辅助功能偏好适配、UI 与等宽字体排版及列表行密度 | 无 |
| `internal/i18n` | 中文（`zh-Hans`）与英文（`en`）文案注册与运行时切换 | 无 |
| `internal/updater` | 实现 `mygo.UpdateSource`（`MirrorSource`）：针对 `update-<target>.json` 并发测速并按耗时排序（15 分钟缓存），支持 `auto` / 固定镜像 / `direct` 与可选保底回退 GitHub 直连；仅依赖标准库与 `mygo/netproxy` | 无 |
| `resources` | 通过 `go:embed` 嵌入应用图标 PNG 与 SVG | 无 |
| `scripts/release` | 读取 `mygo.json`，编排 `go tool mygo build`、便携包、Windows NSIS 安装包、可选签名更新产物（`update-*.json` / `*.tar.gz` / `*.delta`）与 `SHA256SUMS` 生成；支持 `-env-file` 与 `-require-signing`（`make release-signed`） | 无 |

## 核心运行链路

### 1. 双模式进程入口

- **桌面 GUI 模式与双层玻璃壳层。** `main.go` 使用 `mygo_nowebview` 构建标签运行纯原生 MyGo + Onevra 界面，不依赖 WebView 外壳。启动时按 `config.EnsurePortablePaths` 解析数据、缓存与日志位置，打开命令行传入目录或按配置顺序恢复上次打开的项目标签。窗口由 `uiapp.NewWindowShell` 创建，在 Windows 与 macOS 上创建时即启用原生 `Vibrancy` 能力（Windows 需在创建窗口时启用 `WS_EX_NOREDIRECTIONBITMAP`），随后由 `App.SyncWindowBackdrop` 通过 `OnBackdropSync` 调用 `Window.SetVibrancy` 在 `VibrancyTabbed`（Mica Alt）、`VibrancyAcrylic`、`VibrancyMica` 与 `VibrancyNone` 之间动态切换。所有主题共享统一的圆角卡片与浮动胶囊工具栏几何；液态玻璃主题下，标题栏、左侧栏与状态栏在 `c.Vibrancy()` 生效时保持透明透出系统材质，顶部工作区工具栏胶囊切换为 `mygo/plugins/glass` 的 `glass.Group`/`glass.Glass`，而主内容区（日志、Diff、编辑器、冲突与控制台）保持不透明以保留 ClearType 次像素清晰度；在 Windows 10、经典主题或系统开启 `ReduceTransparency` 时自动回退为不透明背景（液态玻璃主题在 Windows 10 下仍保留窗口内 GPU 液态玻璃工具栏）。
- **Linux 桌面玻璃。** `WindowShell` 创建透明窗口，`App.BindDesktopBlur` 在 GTK 主线程通过 `Window.NativeHandle` 取得已映射的窗口，使用 `purego` 解析 GTK 3 与 libwayland-client 符号。Wayland 复用 GDK 的连接与事件队列，监听 `ext_background_effect_manager_v1` 的注册、移除和 `capabilities`，对同一 `wl_surface` 只创建一个效果对象，由下一次 GTK 提交应用模糊区域。X11 探测合成器和根窗口的 `_KDE_NET_WM_BLUR_BEHIND_REGION`，通过窗口同名属性申请模糊。窗口隐藏或关闭时释放代理。
- **Linux 材质选择。** `App.SyncWindowBackdrop` 在能力变化时重新应用当前偏好。`WindowBackdrop` 为空或为 Windows 材质时采用自动模式，检测不到模糊时由 `App.InWindowGlass` 与 `paintInWindowGlassWallpaper` 绘制窗口内玻璃。`system` 允许合成器规则处理透明窗口，`in-window` 固定使用自绘背景，`none`、经典主题和 `ReduceTransparency` 关闭透传。`App.UsesWindowBackdrop` 汇总桌面模糊状态和 MyGo 的 `c.Vibrancy()`，Linux 透传区域叠加主题底色。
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
- **配置与缓存。** 便携运行写入程序旁 `data/`。检测到受管安装目录（如 Windows `Program Files`、NSIS 安装目录、macOS `.app` 或系统只读路径）或目录不可写时，程序自动回落到操作系统用户配置与缓存目录。配置写入采用原子替换，损坏配置不会被静默覆盖。
- **自更新与镜像安全。** `main.go` 将 `updater.MirrorSource` 注入 `mygo.Updater.SetSource` 并注册 `mygo/plugins/updater/native`（无 WebView 依赖，兼容 `mygo_nowebview`）；`uiapp` 仅通过回调（`OnCheckForUpdates`、`OnUpdateMirrorSync`、`OnUpdatePrefsSync`、`OnProbeUpdateMirrors`）与更新器解耦，保证无头 `ui.Tester` 可独立运行。自定义更新源独立强制 HTTPS（仅单元测试允许环回 HTTP）、最多 10 跳 HTTPS 重定向、纯 ASCII `User-Agent: mygo-updater`、剥离 `Authorization` 头、`netproxy.Transport().Clone()` 代理保留与停滞 body watchdog；镜像仅负责加速下载，最终字节数、SHA-256 与 Ed25519 签名仍由 `mygo.Updater` 使用 `mygo.json` 中的 `updates.publicKey` 强制校验。签名私钥保存在仓库外的系统配置目录，仅在手动发布构建时通过环境变量 `MYGO_UPDATER_PRIVATE_KEY`（或 `updates.privateKey`）注入。
- **工作区文件操作。** 文件树读写与外部打开统一经 `os.Root` 沙箱与符号链接校验限制在仓库根目录内；文本保存（`writeWorkspaceTextFile`）执行 `expectedOriginal` 磁盘内容比对（CAS）并采用同目录临时文件 `Sync` 后原子重命名。

## 架构不变量

修改系统结构或新增能力时，必须保持以下约束：

1. **单向分层。** 基础包（`config`、`i18n`、`preview`、`procutil`、`theme`、`updater`、`resources`、`uiapp/diffmodel`、`uiapp/oslaunch`）不得反向依赖其他内部包；`github`、`jj` 与 `uiapp/query` 仅可依赖 `procutil` 或 `jj`；`workspace`、`review` 及 `uiapp` 子包不得反向依赖 `uiapp`。
2. **UI 渲染纯度与生命周期。** `uiapp` 渲染函数不得执行磁盘 I/O 或子进程调用，不得跨帧缓存 `ui.Element` 或 `*ui.Context`。关闭项目标签时必须取消该项目在途上下文并关闭归属弹窗。
3. **写锁与快照一致性。** 同批只读查询必须共享同一个 `--at-op` 操作号。读刷新与守卫检查不得清除正在进行的写锁。
4. **CLI 与路径安全。** 传给 `jj` 的文件路径必须经 `root-file:"..."` 字面 fileset 转义，位置参数前必须加 `--` 分隔符。对分叉提交执行具体版本读写时必须使用精确 Commit ID。
5. **非交互与凭据隔离。** `jj` 与 `git` 子进程统一运行在非交互环境、有界 stdout/stderr 缓冲与进程树清理（Windows Job Object 与 Unix 进程组）下。GitHub Token 等凭据不得出现在远端 URL、明文配置或控制台日志中。
