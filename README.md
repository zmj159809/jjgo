<p align="center">
  <img src="resources/icon.svg" width="56" height="56" alt="jjgo icon">
</p>


<h1 align="center">jjgo</h1>

<p align="center">
  <strong>基于 Go 与 MyGo 构建的跨平台原生 Jujutsu 桌面客户端（Windows / macOS / Linux 三端通用）</strong>
</p>

<p align="center">
  把 DAG、Change ID、工作区、引用、Diff、代码评审、GitHub Pull Requests 和操作时间旅行整合到一个可撤销的桌面工作台。
</p>

<p align="center">
  <strong>中文</strong> · <a href="README.en.md">English</a>
</p>

<p align="center">
  <a href="https://github.com/zmj159809/jjgo">GitHub</a> ·
  <a href="https://zmj159809.github.io/jjgo/">官网文档</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#完整功能">完整功能</a> ·
  <a href="ARCHITECTURE.md">系统架构</a> ·
  <a href="#快捷键">快捷键</a>
</p>

<p align="center">
  <a href="https://awesomemygo.dev/apps/jjgo"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo"></a>
</p>

<p align="center">
  <a href="https://zmj159809.github.io/jjgo/" title="jjgo 官网">
    <picture>
      <source media="(prefers-color-scheme: light)" srcset="docs/images/zh-light/hero-main.png">
      <img src="docs/images/zh-dark/hero-main.png" width="720" alt="jjgo 主界面">
    </picture>
  </a>
</p>

> 截图和动图均由 `ui.Tester` 从真实 MyGo 界面录制，不使用概念稿。

## 为什么是 jjgo

- **保留 Jujutsu 的真实语义**：所有变更最终调用 `jj` CLI，命令预览、错误文本和 operation log 都来自真实仓库状态。
- **围绕工作流组织界面**：日志、工作副本、对比、操作历史、文件与冲突不是互不相干的页面，而是共享同一个项目状态和刷新代次。
- **危险操作有边界**：提交重写、远端删除、评审同步和操作恢复都有确认、命令预览或 MergeGuard 保护。
- **评审记录零工作区污染**：评审数据保存在 `refs/jjgo/review`，不会检出到工作区，也不会产生代码改动。
- **真正的原生桌面体验**：MyGo GPU UI、轻量自有组件层、Windows 融合标题栏、多项目标签、文件编辑器和系统级弹窗，不依赖 WebView 包裹整个应用。

## 操作动图

| Revset 即时筛选 | 六个主视图连续切换 |
| --- | --- |
| <picture><source media="(prefers-color-scheme: light)" srcset="docs/images/zh-light/demo-revset.gif"><img src="docs/images/zh-dark/demo-revset.gif" alt="Revset 动图"></picture> | <picture><source media="(prefers-color-scheme: light)" srcset="docs/images/zh-light/demo-views.gif"><img src="docs/images/zh-dark/demo-views.gif" alt="视图切换动图"></picture> |

| 命名 Revset 收藏 | 全局命令面板 |
| --- | --- |
| <picture><source media="(prefers-color-scheme: light)" srcset="docs/images/zh-light/demo-revset-favorites.gif"><img src="docs/images/zh-dark/demo-revset-favorites.gif" alt="Revset 收藏动图"></picture> | <picture><source media="(prefers-color-scheme: light)" srcset="docs/images/zh-light/demo-command-palette.gif"><img src="docs/images/zh-dark/demo-command-palette.gif" alt="命令面板动图"></picture> |

| 最近仓库历史删除 |
| --- |
| <picture><source media="(prefers-color-scheme: light)" srcset="docs/images/zh-light/demo-recent-history.gif"><img src="docs/images/zh-dark/demo-recent-history.gif" alt="最近仓库删除动图"></picture> |

## 目录

- [快速开始](#快速开始)
- [完整功能](#完整功能)
- [常见工作流](#常见工作流)
- [界面与动图素材](#界面与动图素材)
- [快捷键](#快捷键)
- [数据、评审与安全](#数据评审与安全)
- [架构与目录](#架构与目录)
- [开发与测试](#开发与测试)

## 快速开始

可下载 [v1.0.0-beta.1 公测版](https://github.com/zmj159809/jjgo/releases/tag/v1.0.0-beta.1)，体验新版界面与 AI 提交描述。

### 0.7.0 正式版

| 平台 | 安装方式 |
| --- | --- |
| Linux x86-64 | 需要 GTK 4.14+。用包管理器安装 `.deb` 或 `.rpm`，也可将 `.tar.gz` 解压到可写目录后运行 `./jjgo`。Arch 用户将 `PKGBUILD.zip` 解压到同版本 `.tar.gz` 所在目录，在 `PKGBUILD` 旁运行 `makepkg -si`。 |
| Windows x64 | 运行 `-setup.exe` 安装，或解压 `-portable.zip` 后启动 `jjgo.exe`。当前版本尚无 Authenticode 发布者签名。 |
| macOS 13+ Apple Silicon | 打开 `.dmg`，将 `jjgo.app` 拖入“应用程序”，或解压 `.zip`。当前版本使用 ad-hoc 签名，尚未公证，系统可能拦截首次启动。 |

安装前可使用随版本发布的 `SHA256SUMS` 核对下载文件。Linux arm64、Windows arm64 和 macOS Intel 目前只做交叉编译检查。

### 环境要求

- **Go** 仅源码构建需要 `1.27.3+`，以 [go.mod](go.mod) 为准。
- **MyGo** `v1.0.0-beta.19`（由 `go.mod` 固定），运行环境要求 **macOS 13+** 或 **Linux GTK 4.14+**（Windows x64 保持兼容）。
- **Jujutsu**：`jj 0.47+`，需要位于 `PATH`，或在「偏好设置 → Jujutsu」中指定路径。
- **Git** 用于远端操作、纯 Git 仓库检测和评审 ref 存储。

从桌面图标启动时，jjgo 优先沿用已有 `PATH`，再查找 Cargo、Homebrew、Linuxbrew、WinGet、Git for Windows 和 GitHub CLI 等常见安装目录。

### 开发运行

```powershell
make run
# 或
go run -tags mygo_nowebview .
```

### 构建与打包

```powershell
# 标准二进制：build-<os>/jjgo(.exe)（Windows 输出到 build-win/jjgo.exe 并复制到 build/jjgo.exe；Linux/macOS 为 build-linux/jjgo、build-darwin/jjgo）
make build

# Windows 无控制台 GUI 二进制
make build-gui

# MyGo 原生平台产物
make package

# GitHub Release 安装包、便携压缩包和 SHA256SUMS
make release

# 带签名的 GitHub Release 产物（读取本地被忽略的 .env.release.local 或环境变量）
make release-signed
```

### 维护者合并三端发布包

**使用自己的 Apple Silicon Mac**。打开 Mac 的远程登录，使用现有 SSH 账号。Mac 准备命令行工具和 Go，Linux 或 Windows 准备 `makensis` 和本地更新签名密钥。默认使用 SSH 别名 `mac`，详见[局域网构建指南](scripts/macbuilder/README.md)。

```sh
make release-all
(cd build/release && sha256sum -c SHA256SUMS)
```

宿主机（Linux 或 Windows）自动发送当前 `jj @` 快照，包含已跟踪的工作副本改动。Mac 在临时目录打包并验签，回传产物后清理。更新签名在宿主机完成。Mac 默认复用 Go 编译和模块缓存。运行 `make release-all MACOS_KEEP_CACHE=0` 可改用临时缓存。使用其他地址时运行 `make release-all MACOS_SSH=user@mac.local`。

**手动导入已有的 macOS 产物**。也可以将同一提交和版本构建的 macOS DMG、ZIP、更新归档和 `SHA256SUMS` 一起解压到单独目录，然后运行：

```sh
make release-signed PLATFORM=linux/amd64,windows/amd64,darwin/arm64 MACOS_RELEASE_DIR=/path/to/extracted-macos
(cd build/release && sha256sum -c SHA256SUMS)
```

核对三份 `update-*.json` 后，手动将 `SHA256SUMS` 和其中列出的文件上传到 GitHub Releases。当前预发布标签为 `v1.0.0-beta.1`。

## 完整功能

### 1. 提交图与 Revset

- 多泳道 DAG 提交图，完整展示 Commit ID、最短唯一 Change ID 前缀、作者、时间、摘要、文件数、冲突、不可变、根提交与分歧状态。
- **当前工作区 `@`** 使用高对比胶囊徽章、左侧强调竖条和节点光环高亮。
- 内置 `all()`、`mine()`、`conflicts()`、`::@` 和默认日志预设，支持模糊搜索、`diff_contains()` 改动内容搜索（`Diff` 开关）与 `revset:` 显式转义；`Revset` 按钮仅在点击或回车时执行，避免悬停误触发。
- 支持按仓库命名、保存、编辑和删除 **自定义 Revset 收藏**，菜单标识当前已应用表达式。
- 支持书签祖先链快速过滤、分页加载、加载全部，以及外部 `op_heads` 变化监听。
- 右键提交可执行新建、编辑、说明、复制 Change ID、创建工作区、对比、历史、变更演化、拆分、压合、变基、复制、吸收、格式化（`jj fix`）、反向生成变更（`jj revert`）、书签、标签和放弃。其中 `jj fix` 作用于选中可变非根提交及其可变后代，`jj revert` 可用于不可变提交并在 `@` 上生成反向变更，二者均先展示影响对象与命令预览确认框。

### 2. 节点拖放与多父合并

- 将可变提交拖到目标提交，可选择：
  - 移到目标之上：`jj rebase -r <source> -o <target>`
  - 连同后代移动：`jj rebase -s <source> -o <target>`
  - 插入目标之后：`jj rebase -r <source> -A <target>`
  - 插入目标之前：`jj rebase -r <source> -B <target>`
  - 压缩进目标：`jj squash --from <source> --into <target>`
  - 与目标创建多父合并：`jj new <target> <source…>`
- 多选 2 条提交显示对比与合并横幅；多选 3 条及以上显示 N 父合并，也可使用 `Ctrl+M`（macOS 用 `Cmd+Shift+M`）。
- 拖放支持自动滚动、`Esc` 取消、不可变/根提交源保护、会话内记住上次动作和评审守卫生效。

### 3. 工作副本与局部变更

- 编辑提交说明并执行 `describe`、`commit`、`new`、`edit`、`squash`、`split`、`rebase`、`duplicate`（弹窗可选 `-o`/`-A`/`-B`，默认预填 `@-`）、`absorb`、`restore` 和 `abandon`。
- 工作副本文件列表支持全选、**三态目录/文件勾选**（全选 / 部分选中 / 未选）、单文件还原、全部还原，以及在同一提交中混合整文件与部分选中行提交。
- 在双栏平滑 Diff 中支持**双侧行级部分选择**（与左侧三态文件树双向同步）和变更块内联还原按钮（`>>`，默认弹出确认框，可勾选「不再询问」并在设置页恢复）；在全文模式下单块还原采用原地乐观更新，后台按 FIFO 队列调用 `jj restore`（`--jjgo-partial-editor`）生成真实操作记录并即时同步操作历史，支持逐块 `Ctrl+Z` / `jj undo` 撤销。
- 也可以打开局部操作对话框按 hunk 或具体代码行批量 **Split、Squash 或 Restore**。
- **AI 提交描述草稿生成**（默认关闭）：在工作副本与 Describe 弹窗中按需发起单轮非流式请求，支持 `OpenAI-Compatible`（`/chat/completions`）与 `Anthropic Messages`（`/messages`），可使用官方服务、自定义网关或 Ollama。内置范围提示（全部变更 / 已选文件 / 局部或混合 / 选择失效）、内存级发送预览、敏感文件过滤（`.env`、`*.key`/`*.pem` 等）、来源侧私钥区间核查、常规脱敏（`[REDACTED_SECRET]`）、有界 Diff 预算裁剪（16–128 KiB，默认 32 KiB）、随时取消与还原首次生成前文本，不会自动写入仓库。
- 危险操作显示完整 `jj` 命令预览；陈旧 operation 会让提交操作失效，避免在错误快照上继续写入。
- 分歧 Change ID 会显示独立横幅，支持切换保留版本、切换对比对象、比较差异和放弃指定 divergent commit。

### 4. 工作区、书签与标签

- 侧边栏、提交行徽章、顶栏切换器和底部状态栏同步展示所有 Jujutsu 工作区。
- 从书签、任意提交、右键菜单或命令面板创建 `jj workspace add`。
- 可在新标签页打开工作区目录，删除非默认且非当前工作区；旧版 `jj` 不支持 remove 时自动回退 `workspace forget` 并提示清理目录。
- 书签按 `/` 分层展示和展开，单击即可复用当前快照轻量过滤祖先链，右键可创建、重命名、跟踪、取消跟踪和删除。
- 本地与远程同名标签合并为一行，显示 **本地 / 远程 / 本地 + 远程 / 已同步 / 未同步 / 本地已删除** 状态。
- 支持按远端过滤标签、`-t` 批量或单标签推送、按远端 track/untrack；默认隐藏纯本地 `@git` 追踪引用。

### 5. 任意版本对比与文件预览

- 在 `all()` 范围搜索 Change ID、Commit ID、书签或 Revset，选择任意 From / To 版本并一键交换方向。
- 对比文件列表支持按路径筛选（`Ctrl+F` 聚焦）与状态筛选（`All` / `M` / `A` / `D` / `R/C`）。
- **日志视图差异为只读模式**（显示「只读」徽章）；在日志视图查看 `@` 时提供「在工作副本中操作」按钮一键跳转并复用已加载 Diff，可编辑与局部选择集中在工作副本视图。
- 提供双栏平滑 Diff（全文模式下支持未修改代码折叠/全部展开、词级高亮、差异块计数与跳转）与 Unified Diff、渲染预览、并排预览、忽略空白（`-w`）开关与外部比较入口（调用 JJ 配置的 `ui.diff-editor`，支持纯工具名或 JSON 命令数组，依次读取仓库与用户配置）。
- 支持 Markdown、结构化文本、JSON、TOML、SVG、PNG、JPEG 等文件类型的受控预览。
- Diff 标题栏提供「归属」（Blame）开关与右键字段菜单，可按需开启逐行 **Change ID、作者、修改时间**（不占用未开启时的编辑区高度）；点击逐行归属或文件历史/归属中的 Change ID 可直接跳转到日志对应版本（若被筛选或上限隐藏则自动切换精确 revset 查询）。
- 文件右键菜单支持文件历史、逐行归属和变更演化；文件历史沿 `R`/`C` 重命名/复制链路向后追踪（最多 20 跳）并支持「再加载 200 条」分页；变更演化可与任意已加载快照对比并标记直接前驱。
- 新增、删除、重命名、复制和二进制文件提供按文件操作入口。

### 6. 工作区文件与编辑器

- `Alt+5` 进入仓库文件视图，`Ctrl+S` 保存当前文件。
- 支持新建文件/文件夹、复制粘贴、重命名、删除、复制绝对路径、打开所在目录或在系统编辑器中打开。
- 多标签编辑器保留每个文件的滚动、选择和未保存状态；切换视图不会丢弃草稿。
- 关闭未保存标签时提供保存、放弃或取消；只读文件和二进制文件有明确提示。

### 7. 代码评审与 MergeGuard

- 自动识别非本人提交，维护 **未评审 / 待跟进 / 已确认 / 已过期** 状态。
- 逐文件勾选已阅；显示已阅文件数、备注和整体评审进度。
- 提交内容变化后检测过期版本，并可直接与上次评审提交对比。
- 支持 Markdown 汇总导出、单独推送评审记录，或在 Push 时同步。
- 合并、变基、压合等操作可经过 MergeGuard，提示范围内仍未确认的非本人变更。
- 评审记录保存在 `refs/jjgo/review`，不会触碰工作区代码。

### 8. GitHub 仓库与 Pull Requests

- 从 GitHub 仓库列表或 `owner/repo` / HTTPS / SSH 地址克隆并打开。
- 支持 `gh` CLI 登录，也支持跨平台系统安全存储保存 PAT（Windows DPAPI、macOS Keychain、Linux Secret Service），并将 `gh CLI` 登录态与本地保存项的 5 态徽章（未保存 / 已保存 / 需解锁 / 服务不可用 / 待清理）分开展示。
- PR 列表支持 Open / Closed / All 过滤、分页、检查状态摘要和浏览器打开。
- 检出 PR 时以 PR head 为父节点创建新的工作副本，不覆盖本地未提交说明。
- 创建 PR 前推送源书签，再选择目标 base、标题和正文提交。
- GitHub 仓库改名或转移后，可在远端对话框更新 URL 再继续访问。

### 9. 操作历史时间旅行与 JJ 控制台

- `Alt+4` 切换到操作历史时默认打开「按天」视图并仅加载最近 100 条 `jj op log`（非 Operations 视图初始跳过加载）；在末页或最旧时段点击下一页/下一时段会自动递增续拉下 100 条，点击「加载全部」可一次拉取完整历史直至根操作；已加载全量或续拉多批后新操作会优先增量拼接，避免重复拉取。
- 支持按天 / 按周 / 按月 / 全部（`全部` 置末）分组，首页、上一页、页码选择、下一页、末页，以及 25 / 50 / 100 条分页。
- 可隐藏工作副本自动快照，并保留当前时间段和有效页码。
- 查看 `jj op show` 详情，执行 `op restore` 或 `op revert`；支持右键「删除此操作」（`jj op abandon`）、「删除此操作及之前历史」（`jj op abandon ..`）与顶部「清理全部」（`jj op abandon -- ..@-`，兼容合并节点多父分支），强制不可跳过的标红二次确认，并可选勾选 `jj util gc --expire=now`；未勾选 GC 时会自动缓存最近一次删除前的旧 HEAD，在离开此页面且未产生新操作前可通过页内「回溯」（`jj op integrate`）恢复；也支持全局 `undo` / `redo`。
- 底部 JJ 控制台记录关键命令、耗时、退出码和输出；查询与 dry-run 不污染日志。

### 10. 冲突、诊断与桌面集成

- 整文件三栏冲突编辑器（Ours / Result / Theirs）：可伸缩/收起的左侧冲突文件侧栏（支持文件树与平铺切换、路径搜索、全部/待解决/已解决状态筛选及类型徽标与目录级冲突计数）、GoLand 风格双贝塞尔飘带、可折叠未冲突上下文、按行勾选合并、逐块 `»`/`«` 接受、`:ours`、`:theirs`、`:editor`、外部合并工具和文件切换。
- 对齐 GoLand 的非二进制文本冲突处理：支持 `Add/Add`、`Mod/Del`（含空文件冲突，默认展示决策卡片并支持与三栏视图互切；有未保存草稿时返回卡片会弹出丢弃确认框）、`(no terminating newline)`（`No EOL`）、3+ 侧冲突（侧选择器切换对比并保留显式「直接保留基线」/「整文件：直接保留基线」）以及 `+x` 可执行位差异切换；不支持的冲突类型提供详情提示与外部合并工具兜底按钮。
- 冲突文件未保存时切换、关闭或丢弃会明确保护草稿。
- JJ Doctor 检查作者姓名、邮箱和远端，并支持添加、修改 URL、重命名和删除远端。
- 原生 `WindowShell` 材质窗口壳层集成 Windows 融合标题栏（应用菜单、偏好快捷按钮、多项目标签与拖拽/双击最大化）及 macOS 透明材质适配。
- 外部终端执行 `jj` 后通过 `op_heads` 监听增量刷新。
- 欢迎页支持打开本地仓库、GitHub 导入、初始化 JJ 仓库，以及删除最近仓库历史。

### 11. 主题、字体、缩放与双语

- **9 项主题预设**：跟随系统深浅色（JetBrains Dark / Light）、3 套液态玻璃主题（`液态玻璃（自动）`、`液态玻璃（浅色）`、`液态玻璃（深色）`）与 5 套经典主题（JetBrains Dark、JetBrains Light、Catppuccin Mocha、Tokyo Night、Nord）。
- 在「偏好设置 → 外观」选择液态玻璃主题后，Windows 和 Linux 均可实时预览五档**窗口背景材质**。
  - 「自动（推荐）」优先使用 Windows 的 Mica Alt 或 Linux 桌面模糊。系统材质不可用时切换到「窗口内玻璃」。
  - 「云母」减弱壁纸颜色，「毛玻璃」让背景更通透。Windows 11 22H2 及以上版本使用原生 Mica 和 Acrylic，Linux 在桌面模糊上叠加不同浓度的主题底色。
  - 「窗口内玻璃」使用应用绘制的渐变背景。「不透明」使用纯色背景和工具栏。日志、Diff 和编辑器内容区在五档下均保持不透明。
  - Linux 在 Wayland 下检测 `ext-background-effect-v1` 的模糊能力（已在 niri 26.04 验证），在 X11 下检测合成器与根窗口的 `_KDE_NET_WM_BLUR_BEHIND_REGION` 属性。若「毛玻璃」只显示透明背景，可在合成器中为 jjgo 启用模糊规则，或选择「窗口内玻璃」。
  - macOS 提供 `Mica Alt`、`Acrylic 亚克力`、`Mica 云母` 与「仅窗口内玻璃」。开启系统「降低透明度」时，所有平台都使用不透明背景。
- UI 字体与等宽字体独立配置，支持自定义字体栈和字号。
- 全局缩放 80%–150%，列表行高支持紧凑 / 标准 / 宽松。
- 6 分页偏好设置：外观、字体、Jujutsu（含「还原单个差异代码块（`>>`）前弹出确认框」开关）、集成与安全（含 GitHub 凭据状态、AI 配置管理和隐私说明）、快捷键、关于（含应用自更新、国内镜像自动测速优选、自定义 HTTPS 镜像前缀与保底回退直连开关）。
- **管理 AI 配置**。在「偏好设置 → 集成与安全 → 管理 AI 配置」新增、编辑或删除命名配置。每份配置保存协议、地址、凭据和上次选用的模型。同一地址可以添加不同 Key 的配置。选用系统安全存储并保存后，重启可复用 Key。升级时，旧配置和已保存的凭据会迁入「默认配置」。删除配置会一并清除其凭据。系统暂时无法清理时，可在管理界面重试。
- **选择 AI 模型**。在「AI 提交描述」中选择配置，应用即向该服务自动请求模型列表（`GET …/models`）。点模型框右侧箭头搜索并选择，也可刷新或手填模型 ID。保存偏好设置后可恢复选择。Ollama 请使用兼容地址 `http://localhost:11434/v1`。附加指令、历史标题风格参考、已有描述参考、脱敏、Diff 预算和超时适用于所有配置。
- **测试 AI 连接**。保存服务配置后，在管理界面打开「测试连接」。有已保存模型时会自动填入。可从该服务的列表选择，也可直接输入模型 ID。临时模型只用于测试弹窗中的探测请求，提交描述继续使用已保存的模型。
- **局域网服务**。支持可信局域网中的私有 IP 地址，例如 `http://192.168.1.10:3425/v1`。局域网 HTTP 直连并要求 Key，传输内容未加密。公网服务请使用 HTTPS。仅本次会话的 Key 在退出时清除。
- **核对草稿**。发送预览在确认时重新读取凭据。选择失效后请重新勾选或明确选择全部变更。生成后更改选择或目标版本，提交或保存工作副本描述前可取消、重新生成或确认沿用原草稿。
- **应用自更新** 支持镜像测速、自定义 HTTPS 镜像和 GitHub 直连回退。公测版按语义版本查找包含当前平台更新清单的更高预发布版或稳定版。升级到稳定版后只接收稳定版。所有更新包和增量补丁都通过 Ed25519 签名和 SHA-256 校验。应用内安装需要可写的安装目录，通过系统包管理器安装到 `/opt` 的用户请用包管理器升级。
- 中文 / English 运行时切换；应用内还包含快捷键搜索和可访问性名称。
- Revset 收藏、最近项目、视图、Diff 布局、9 个分栏比例（防抖异步原子写入）、字体、主题、缩放和仓库偏好持久化。
- 单提交与区间 `diff --summary` / `diff --stat` 并发读取；切换回相同 Diff 跳过重复加载；引用侧栏、未评审计数与操作历史分页均带缓存。

## 常见工作流

### 评审他人的提交

1. 在日志顶部选择 `Unreviewed`、`Pending`、`Confirmed` 或 `Stale`。
2. 在右侧评审面板标记状态、勾选已阅文件并保存备注。
3. 内容变化后点「与上次评审版本对比」，或导出 Markdown / 同步评审 ref。

### 整理本地提交

1. 在工作副本勾选文件，或在 Diff 中选择 hunk / 行。
2. 选择 Split、Squash、Restore 或拖放 rebase。
3. 核对 `jj` 命令预览并确认；需要时立即 `Ctrl+Z` 撤销。

### 创建独立工作区

1. 在书签、提交右键菜单或命令面板选择 Create Workspace。
2. 输入名称、目标 revision 和目录。
3. 直接从侧边栏在新标签页打开该工作区。

### 恢复历史状态

1. 打开 Operations（默认「按天」并加载最近 100 条；翻到末页/最旧时段点击下一页或下一时段会自动续拉下 100 条，也可直接点击「加载全部」）。
2. 按时间或页码定位目标操作并查看 `op show`。
3. 执行 Restore 或 Revert，确认影响后继续。

### 推送代码、标签与评审

1. `Ctrl+Shift+K` 打开 Push。
2. 选择远端、书签或标签范围，先查看 `--dry-run`。
3. 可选择同时推送评审记录；评审失败不会回滚已成功推送的代码。

## 界面与动图素材

真实界面截图和动图保存在 [docs/images](docs/images)（`en-dark` 位于根目录以兼容外部链接，其余三套位于 `en-light/`、`zh-dark/`、`zh-light/`，网页会随语言与深浅色主题自动切换）：

| 素材 | 说明 |
| --- | --- |
| `hero-main.png` / `screenshot-main.png` | 主日志、工作区、引用与 Diff |
| `demo-revset.gif` | Revset 搜索与提交图收窄 |
| `demo-views.gif` | Log、Working Copy、Compare、Operations、Files 连续切换 |
| `demo-revset-favorites.gif` | Revset 收藏菜单与管理对话框 |
| `demo-command-palette.gif` | 全局模糊命令面板 |
| `demo-recent-history.gif` | 欢迎页删除最近仓库历史 |
| `view-*.png` | 核心视图静态截图（含 `view-conflict.png` 冲突解决） |
| `view-code-review.png` | 代码评审状态、备注与文件进度 |
| `dialog-*.png` / `welcome-recent.png` | 弹窗与欢迎页静态截图 |
| `workspace-tracking.png` | 工作区文件树浅/深色状态徽章（`TestCaptureWorkspaceTracking`） |

素材由 [docs_assets_test.go](internal/uiapp/docs_assets_test.go) 从真实 `ui.Tester` 输出。重新生成：

```powershell
make docs-assets
```

该目标在 Windows、macOS 和 Linux 上使用对应 shell 设置 `JJGO_CAPTURE_DOCS=1`。

## 快捷键

下表使用 Windows 和 Linux 键位。macOS 将 `Ctrl` 换成 `Cmd`、`Alt` 换成 `Option`，创建合并使用 `Cmd+Shift+M`，保留系统的 `Cmd+M` 最小化操作。

| 快捷键 | 功能 |
| --- | --- |
| `Alt+1` / `Alt+2` / `Alt+3` / `Alt+4` / `Alt+5` | 日志 / 工作副本 / 对比 / 操作历史 / 工作区文件 |
| `Ctrl+Shift+A` / `Ctrl+P` | 全局模糊命令面板 |
| `Ctrl+,` | 偏好设置 |
| `Ctrl+F` | 聚焦日志搜索 / Revset，或在对比视图聚焦文件路径筛选 |
| `Alt+Up` / `Alt+Down` | 跳到上一处 / 下一处差异块（Log / Working Copy / Compare） |
| `Ctrl+S` | 保存当前工作区文件 |
| `Ctrl+K` | 跳转到工作副本 |
| `Ctrl+N` | 基于选中提交新建变更 |
| `Ctrl+M` | 创建 N 父合并 |
| `Ctrl+D` | 对比两条选中提交或已固定基准 |
| `Ctrl+T` | Fetch 全部远端 |
| `Ctrl+Shift+K` | 打开 Push 预览 |
| `Ctrl+Z` | Undo |
| `Ctrl+Y` / `Ctrl+Shift+Z` | Redo |
| `F5` | 刷新当前仓库 |

## 数据、评审与安全

- 便携模式把配置、缓存和日志放在可执行文件旁 `data/`；`go run` / `go test` 使用当前工作目录或临时目录。
- 受管安装版和不可写目录使用系统用户配置与缓存目录下的 `jjgo`。Linux 的 `~/.local/jjgo.app` 也按安装版处理。
- **Linux 旧版用户重装前请备份 `~/.local/jjgo.app/data/`**。MyGo 的 `install.sh` 会替换整个应用目录。若启动新版时旧数据仍在，jjgo 会将缺失的 `config.json` 和 `reviews/*.json` 复制到用户配置目录，保留原件并跳过已有配置和已迁移的评审。若已重装，可先将备份恢复到原位置再启动。
- 配置通过 `config_revision` 与跨进程锁原子合并写入，损坏的配置不会被静默覆盖。迁移失败时本次会话的配置只读，下次启动重试。
- **跨平台凭据隔离与 AI 隐私边界**：GitHub PAT 与 AI API Key 独立授权。每份 AI 配置拥有独立凭据，并校验协议和规范化端点绑定。Windows 沿用 DPAPI（兼容既有 `encrypted_github_pat`），macOS 通过 `purego` 调用本地 Keychain，Linux 通过 `godbus/dbus/v5` 访问本机 Secret Service 会话总线。AI 凭据严格单源解析（仅本次会话 / 环境变量 / 系统安全存储 / 仅环回无 Key）。生成请求排除未保存草稿、作者邮箱、仓库绝对路径和本地操作号，并拒绝 3xx 重定向与自动重试。
- 欢迎页可直接移除最近仓库历史，磁盘上的仓库文件不会被删除。
- 旧版 `data/reviews/<repo_hash>.json` 会在打开仓库时迁移到 Git ref，并保留 `.migrated` 备份。
- `refs/jjgo/review` 以 Git 对象存储，不会出现在工作区，也不产生代码改动。
- **不要在工作副本执行 `git checkout refs/jjgo/review`**，否则可能清空工作区并触发误删快照。

安全查看评审明文：

```powershell
jj git root
git ls-tree -r --name-only refs/jjgo/review
git show refs/jjgo/review:<reviewerKey>/<ChangeID>.json
git log --stat refs/jjgo/review
```

导出到临时目录：

```powershell
mkdir C:\temp\jjgo-reviews
git archive refs/jjgo/review | tar -x -C C:\temp\jjgo-reviews
```

## 架构与目录

`jjgo` 采用四层单向依赖架构。`main.go` 负责双模式入口、自更新插件与原生窗口装配，`internal/uiapp` 承载 MyGo 1.0 保留式信号驱动视图与多项目状态，`internal/workspace` 与 `internal/review` 负责 `--at-op` 原子快照、外部监听和 `refs/jjgo/review` 评审编排，底层由 `internal/ai`、`internal/jj`、`internal/config`、`internal/secret`、`internal/github`、`internal/preview`、`internal/theme`、`internal/icons`、`internal/uikit`、`internal/updater`、`internal/i18n` 与 `resources` 提供无循环依赖的基础能力。

完整目录树、模块依赖图、核心数据流与安全不变量已拆分至 [ARCHITECTURE.md](ARCHITECTURE.md)。

## 开发与测试

```powershell
# 快速测试，建议多核并行
go test -short ./... -parallel 8

# 全部测试
make test

# 分类测试
make test-core
make test-jj
make test-ui
make test-slow

# MyGo UI 生命周期静态检查
go tool mygo vet .

# 静态检查 + 测试 + 构建
make check
```

UI 测试使用 `ui.NewTester`，真实 `jj` 集成测试会自动创建隔离仓库。并行慢测可能受本机负载影响；失败时优先单独复跑具体用例，而不是将全部测试串行化。

---

<p align="center">
  Built with <a href="https://github.com/egoist/mygo">MyGo</a>,
  <a href="https://lucide.dev">Lucide</a>,
  <a href="https://jj-vcs.github.io/jj/">Jujutsu</a> and Go.
</p>
