# jjgo — 基于 MyGo + Onevra 的 Windows Jujutsu 桌面客户端设计规划书

> 文档状态：方案设计定稿 v4（待独立实施会话执行）  
> 目标平台：Windows（后续可扩展至 macOS / Linux）  
> 核心技术栈：Go 1.27.3 + MyGo (`github.com/egoist/mygo v0.11.0`) + Onevra (`github.com/oneo-me/onevra/source`) + Jujutsu (`jj 0.47.1+`)

---

## 1. 项目概述与核心设计原则

**jjgo** 是一款面向 Windows 的纯原生 Jujutsu (`jj`) 图形化桌面客户端，无需 WebView2 / Electron 运行时，基于 **MyGo** 的 Direct3D 11 + DirectWrite 渲染引擎与 **Onevra** 原生组件库构建。

### 1.1 核心设计哲学：JJ 原生思路优先 + JetBrains 级操作效率
- **遵循 Jujutsu 原生心智模型（不硬套 Git 方式）**：
  - **无暂存区（No Staging Area）、无 Stash**：工作副本 `@` 本身就是一个实时自动快照的真实变更（Change），用户直接编辑当前变更或基于任意变更开启新变更。
  - **Change 优先（Change ID First）**：以跨改写保持不变的 `Change ID` 为一等标识，配合 `Commit ID` 快照指纹、Divergent 分叉偏移标记（如 `qpvuntsm/0`）与 **`Evolog`（单变更演化历史）** 直观展现每次改写、压缩与变基。
  - **原生 JJ 工作流动词**：围绕 `New`（新建/多父合并）、`Edit`、`Describe`、`Commit`、`Squash`、`Split`（按文件拆分）、`Absorb`（自动吸收回祖先）、`Rebase`、`Resolve`（冲突处理）、`Abandon`、`Workspace`（多工作区）、`Op Log / Op Restore` 组织操作。
  - **Bookmarks 如实呈现**：按 JJ 语义将 Bookmark 清晰定位为“指向提交的可移动书签指针”（不会随 `jj new` 自动前移），提供 `bookmark set` / `advance` / `track` 等原生能力，而非强行伪装成 Git HEAD 分支。
  - **冲突一等公民**：冲突作为提交状态的一部分清晰标识，不阻断 `rebase` / `new` / 切换工作副本，并提供原地选边解决、外部三方合并与冲突区块导航。
- **借鉴 JetBrains IDE 的空间布局与效率习惯**：
  - 采用 JetBrains 风格的高密度可调分栏布局、快捷键体系、顶部快速 Bookmark 切换弹窗、多项目标签页、单文件历史与逐行 Annotate、命令面板与底部可折叠命令控制台。

### 1.2 核心能力清单
1. **图形化 JJ 提交图、单变更演化、多工作区与操作日志**：
   - GPU 渲染的虚拟化 DAG 提交图（支持多选对比、拖拽改写历史、`@`/多 Workspace/Bookmark/Tag/Conflict/Divergent/Immutable/评审状态徽章）。
   - 单变更演化记录（`jj evolog`）与仓库级操作日志（`jj op log` / `jj op show` / `Undo` / `Redo` / 确认后 `jj op restore` 时间旅行）。
   - 同仓库多工作区支持（`jj workspace list / add / forget / update-stale`）。
2. **任意两次记录对比（Compare Any Two Revisions）**：
   - 支持提交图 `Ctrl+Click` 多选任意 2 条记录直接对比、右键“设为对比基准”、任意 JJ Revset 选择器、Divergent 分叉双版本一键对比、以及同一变更的不同 `evolog` 快照对比。
3. **常见文件格式原生预览与文件追溯**：
   - 在代码 Diff 视图之外，支持 **Markdown (`.md`)**（复用 Onevra 内置 GFM 渲染器）、**常见图片**（PNG/JPG/WebP/GIF/BMP）、**矢量图 (`.svg`)**、**结构化配置 (`.json`/`.toml`/`.yaml`)** 的单侧渲染预览与前后双栏对比预览。
   - 支持单文件变更历史（`jj log <path>`）与逐行归属（`jj file annotate`）。
4. **可视化冲突解决与 Divergent 引导**：
   - 冲突文件一键 `:ours` / `:theirs`、调用外部三方合并工具（`jj resolve`）、外部编辑器打开，以及冲突区块上/下跳转。
   - Divergent Change 自动识别偏移号，提供一键对比两分叉与保留/丢弃引导。
5. **非本人修改评审标记与合并前提醒**：
   - 自动识别非本人作者的修改（`mine()` + 用户自定义本人邮箱别名列表），提供 **未评审 / 已确认 / 待定** 三种状态、变更级/文件级多行备注、文件级“已阅”勾选进度与 Markdown 评审报告导出；记录 `Change ID + Commit ID` 快照以自动感知内容更新。
   - 合并前自动检查待合入范围内的他人改动，若存在 **未评审 / 待定 / 内容已更新** 项，拦截并弹出详细提醒列表。
6. **多项目同时管理与仓库健康诊断（JJ Doctor）**：
   - 顶部多项目标签栏、独立视图状态保持、基于 `--at-op` 原子快照与 `mygo.WatchFiles` 监听 `.jj/repo/op_heads` 自动刷新。
   - 启动/打开仓库自动检查 `user.name`/`user.email` 配置、普通 Git 仓库一键 `jj git init --colocate` 接入、Git Remote 管理与 `stale working copy` 一键修复。
7. **危险操作确认**：统一警示确认对话框，默认聚焦取消按钮，列出受影响对象详情与完整 `jj` 命令预览。
8. **多主题与中英文双语**：6 套预设主题（跟随系统、JetBrains Dark/Light、Catppuccin Mocha、Tokyo Night、Nord），中英文默认跟随系统语言并支持运行时热切换。
9. **GitHub 仓库导入**：支持 URL/简写直接克隆与浏览个人 GitHub 仓库列表（优先复用本机 `gh` CLI 登录态，支持 DPAPI 加密 PAT 回退）。

### 1.3 已确认的关键决策
| 决策项 | 已确认方案 |
| :--- | :--- |
| 工程目录位置 | 仓库根目录 `d:\project\golang\src\jjgo\`（已完成从 `jjgo/` 子目录迁移） |
| UI 组件库选型 | **Onevra** (`github.com/oneo-me/onevra/source`) + **MyGo** 底层原生能力协同 |
| 工作流理念 | 以 **Jujutsu 原生逻辑** 为主，借鉴 JetBrains 的高密度布局与快捷键习惯，不硬套 Git 暂存/分支语义 |
| GitHub 导入方式 | **URL 直接克隆** + **GitHub 仓库列表浏览**（优先复用本机 `gh` 登录态，同时支持手动 PAT 回退） |
| Bookmark 默认切换行为 | 主切换动作默认执行 `jj new <bookmark>`（安全、符合 JJ 习惯），右键菜单同时提供 `Edit (jj edit <bookmark>)` |
| 评审与合并拦截 | 仅对非本人修改（`!mine && !inAliasEmails`）启用三态评审（未评审 / 已确认 / 待定）+ 备注 + 文件已阅进度；合并前存在未评审/待定/过期项强制弹窗提醒（支持直达评审、批量确认或显式忽略继续） |

---

## 2. 技术栈与 MyGo + Onevra 分工架构

### 2.1 运行环境与核心依赖
- **Go**：`1.27.3`（`windows/amd64`）
- **MyGo**：`github.com/egoist/mygo v0.11.0`（纯原生构建 `-tags mygo_nowebview`，无 WebView2 依赖）
- **Onevra**：`github.com/oneo-me/onevra/source`（实施首步执行 `go get github.com/oneo-me/onevra/source@latest` 并核对 `mygo` 版本兼容）
- **外部 CLI**：`jj`（已验证本机 `0.47.1`，支持模板 `json({...})` 与 `mine()`）、可选 `gh`（已验证本机 `2.96.0`）

### 2.2 Onevra 与 MyGo 职责分工矩阵

| 能力领域 | 选型归属 | 具体包 / API | 用途说明 |
| :--- | :--- | :--- | :--- |
| **窗口壳与设计体系** | **Onevra** | `source/shells/plain`、`source/theme` | 窗口壳体、顶栏承载、语义化 Token 与明暗外观协同 |
| **标准交互与反馈控件** | **Onevra** | `source/components` | 按钮、Loading 按钮、输入/多行框、下拉选择、复选框、开关、徽章、进度条、Tabs、Collapsible、Toast、Tooltip |
| **对话框与命令面板** | **Onevra** | `source/components`（`Dialog`、`AlertDialog`、Command Palette） | 合并前评审提醒、危险操作确认、Merge/Push/GitHub 导入/Rebase/Split/Workspace/JJ Doctor/Settings 弹窗、全局模糊命令面板 |
| **Markdown 与代码预览** | **Onevra** | `source/components`（GFM Markdown 渲染器、语法高亮代码块） | `.md` 文档原生渲染预览与前后对比、`jj` 命令预览、`jj op show` 详情展示 |
| **矢量图标体系** | **Onevra** | `source/icons/lucide` | 全套原生懒解析 Lucide 图标（分支、提交、合并、冲突、评审勾选/问号、对比、预览、工作区、诊断、GitHub 等） |
| **高密度可拖拽分栏** | **MyGo `ui`** | `ui.Split`、`ui.SplitVertical`、`ui.SplitPercent` | JetBrains 风格三栏 / 上下可调分栏布局，持久化分栏比例 |
| **万级虚拟化表格与树** | **MyGo `ui`** | `ui.Table`、`ui.Outline`、`ui.List`、`ui.PopoverMenu` | 高密度提交日志表（支持 `ui.Selection` 多选与拖拽改写）、目录树文件列表、主题化右键菜单（`ui.PopoverMenus`） |
| **GPU 矢量 DAG 提交图** | **MyGo `ui`** | `elem.Draw` + `ui.Painter` (`Line`/`Fill`/`Stroke`/`StrokePolyline`) | 单元格内直接绘制 60fps 泳道线、节点圆环与贝塞尔合并曲线 |
| **专业代码 Diff 与 Annotate** | **MyGo `ui/editor`** | `editor.DiffView`、`editor.View`、`editor.ParsePatch`、`editor.SetPatchFiles` | 虚拟化语法高亮并排/单栏 Diff、词级行内差异、Hunk 导航、逐行 Annotate 边栏与冲突区块高亮 |
| **图片/SVG 原生渲染** | **MyGo `ui`** | `ui.Image`、`ui.Bitmap`、`ui.ParseSVG`、`ui.Icon` | PNG/JPG/WebP/GIF/SVG 文件预览与前后双栏对比 |
| **OS 能力与文件监听** | **MyGo** | `mygo.Dialog`、`mygo.WatchFiles`、`mygo.Shell`、`mygo.Clipboard`、`mygo.App`、`locales/zh-Hans` | 目录/保存对话框、`.jj/repo/op_heads` 监听、资源管理器定位、外部程序打开、系统语言探测与内置控件中文化 |

---

## 3. 系统架构与目标工程目录

### 3.1 分层架构图

```mermaid
flowchart TB
    subgraph UI["internal/uiapp (Onevra + MyGo 原生 UI 层)"]
        Shell["Onevra Plain Shell + 多项目 Tab Bar"]
        Toolbar["JJ 原生工具栏 + Bookmark/Workspace 快切 + Lucide 图标"]
        LogView["Log 视图 (书签树 + 多选/拖拽 DAG 表 + Evolog + 评审条 + Divergent 引导)"]
        WorkingView["Working Copy 视图 (@ 变更 / 冲突解决 / Split / Squash / Absorb)"]
        CompareView["Compare 视图 (任意两次记录对比 + 方向交换 + 统计)"]
        PreviewPane["通用差异与预览面板 (DiffView / Annotate / 冲突跳转 / Markdown / 图片 / SVG)"]
        OpView["Operations 视图 (jj op log 时间线 + op show + op restore)"]
        Dialogs["Onevra 弹窗 (合并前评审提醒 / 危险确认 / Merge / Push / GitHub / Doctor / Workspace / 命令面板)"]
        Console["底部状态栏 & 可折叠 JJ 命令控制台"]
    end

    subgraph Core["应用状态与领域服务层"]
        WSMgr["internal/workspace (多项目状态管理 & --at-op 原子快照 & WatchFiles)"]
        Review["internal/review (非本人三态评审 + 文件已阅 + 备注 + Stale 校验 + MD 导出 + MergeGuard)"]
        Preview["internal/preview (文件类型探测 + 冲突区块解析 + 二进制/大小保护 + 结构化格式化)"]
        Theme["internal/theme (Onevra 6 套主题 + Diff 配色 + 8 色 DAG 泳道 + 评审色)"]
        I18n["internal/i18n (中英双语词条 + 系统语言探测)"]
        Config["internal/config (%AppData%/jjgo/config.json + Windows DPAPI)"]
    end

    subgraph Infra["外部交互与算法引擎"]
        JJ["internal/jj (jj 0.47 CLI 封装 + --at-op 只读隔离 + CommitID 定址 + DAG 泳道算法)"]
        GH["internal/github (gh CLI 检测 + GitHub REST API 客户端)"]
    end

    Shell --> Toolbar & LogView & WorkingView & CompareView & OpView & Dialogs & Console
    LogView & WorkingView & CompareView --> PreviewPane
    UI --> WSMgr & Review & Preview & Theme & I18n & Config
    WSMgr --> JJ
    Review --> JJ
    Dialogs --> JJ & GH & Review
```

### 3.2 目标目录结构

```text
d:\project\golang\src\jjgo\
├── docs\
│   └── implementation-plan.md          # 本设计规划书
├── resources\
│   └── icon.png                        # 应用图标
├── internal\
│   ├── config\
│   │   ├── config.go                   # 应用配置结构（含 SelfEmailAliases 等）与原子持久化
│   │   ├── dpapi_windows.go            # Windows DPAPI 敏感令牌加解密
│   │   └── config_test.go
│   ├── i18n\
│   │   ├── i18n.go                     # 翻译器、系统语言解析与热切换
│   │   ├── zh_hans.go                  # 简体中文词条表
│   │   ├── en.go                       # 英文词条表
│   │   └── i18n_test.go
│   ├── theme\
│   │   ├── theme.go                    # 6 套主题定义（Onevra Token + ui.Theme + editor.Theme + DAG 色板 + 评审状态色）
│   │   └── theme_test.go
│   ├── jj\
│   │   ├── runner.go                   # Runner 接口、非交互远端环境变量、超时与命令日志记录
│   │   ├── exec_windows.go             # Windows 无黑框子进程启动封装
│   │   ├── types.go                    # Revision / EvologEntry / Bookmark / Workspace / ChangedFile / AnnotateLine / Operation / DoctorReport
│   │   ├── client.go                   # jj 0.47 JSON 模板、--at-op 原子只读、两阶段单文件 Diff、CommitID 写命令、Resolve/Workspace/Annotate
│   │   ├── client_test.go              # 基于 t.TempDir() 的真实 jj 集成测试
│   │   ├── graph.go                    # 纯 Go DAG 泳道分配与边路由算法
│   │   └── graph_test.go               # 分叉/合并/截断等拓扑单测
│   ├── review\
│   │   ├── types.go                    # Status (unreviewed/confirmed/pending)、Record (含 ReviewedFiles)、MergeCheckResult
│   │   ├── store.go                    # %AppData%/jjgo/reviews/<repo-hash>.json 原子读写与 Stale 判定
│   │   ├── guard.go                    # 合并前未评审检查器（Revset + SelfEmailAliases 过滤）
│   │   ├── export.go                   # 评审进度 Markdown 报告导出
│   │   └── review_test.go              # 状态流转、多邮箱判定、CommitID 变更过期、合并拦截、导出单测
│   ├── preview\
│   │   ├── detector.go                 # 文件格式识别（Markdown / Image / SVG / JSON / TOML / YAML / Code / Binary）
│   │   ├── conflict.go                 # JJ 冲突区块（<<<<<<< Conflict / %%%%%%% / +++++++）位置解析
│   │   ├── format.go                   # JSON/TOML/YAML 格式化与大文件安全阈值裁剪
│   │   └── preview_test.go
│   ├── github\
│   │   ├── client.go                   # gh CLI 认证探测、GitHub REST API、URL 规范化
│   │   └── client_test.go
│   ├── workspace\
│   │   ├── manager.go                  # 多项目注册、切换、持久化同步
│   │   ├── project.go                  # 单项目 --at-op 原子刷新、refreshGen 防乱序、WatchFiles 监听、评审存储绑定
│   │   └── manager_test.go
│   └── uiapp\
│       ├── app.go                      # 根状态、Onevra Shell 组装、全局快捷键、欢迎页、命令面板
│       ├── toolbar.go                  # 顶部多项目 Tab Bar、JJ 原生工具栏、Bookmark/Workspace 快切 Popover
│       ├── log_view.go                 # Log 视图（书签树 + 多选/拖拽 DAG 表 + Evolog + Divergent 引导 + 评审条）
│       ├── graph_render.go             # GPU 提交图单元格绘制逻辑（ui.Painter）
│       ├── working_view.go             # Working Copy (@) 原生工作副本视图（冲突解决 / Split / Squash / Absorb / Describe）
│       ├── compare_view.go             # 任意两次记录对比视图（From/To 选择器、方向交换、变更树）
│       ├── preview_view.go             # 通用 Diff / 冲突跳转 / Annotate / 文件历史 / Markdown / 图片 / SVG 预览组件
│       ├── review_panel.go             # 非本人修改评审状态条、文件级已阅进度、备注面板与 Markdown 导出
│       ├── ops_view.go                 # Operations 操作日志与时间旅行视图
│       ├── dialogs.go                  # 合并前评审提醒、危险确认、Merge、Push 预览、GitHub 导入、Rebase、Split、Workspace、JJ Doctor、设置弹窗
│       ├── console.go                  # 底部状态栏与可折叠 JJ 命令日志抽屉
│       └── app_test.go                 # 基于 ui.NewTester 的无头 UI 回归测试
├── go.mod
├── go.sum
├── mygo.json
├── main.go                             # 应用入口、单实例锁、菜单栏、zh-Hans 本地化注入
└── main_test.go
```

---

## 4. 核心模块详细设计

### 4.1 配置管理与安全存储（`internal/config`）
- **存储路径**：`%AppData%\jjgo\config.json`（临时文件 + `os.Rename` 原子写入）。
- **核心字段**：
  - `Projects []ProjectEntry`（`ID`, `Name`, `Path`, `LastOpened`, `ActiveView`, `DiffLayout`, `PreviewMode`, `RevsetPreset`, `SplitRatios`）
  - `ActiveProjectID`、`ThemeID`（默认 `"system"`）、`Locale`（`""` / `"zh-Hans"` / `"en"`）
  - `JJBinary`（默认 `"jj"`）、`DefaultCloneDir`、`BookmarkSwitchMode`（默认 `"new"`，可选 `"edit"`）、`LogLimit`（默认 `200`）
  - `ReviewGuardEnabled`（默认 `true`）、**`SelfEmailAliases []string`**（本人额外邮箱别名列表，防止跨公司/个人邮箱误判他人修改）、`MaxPreviewBytes`（默认 2MB）
  - `RemoteTimeoutSec`（默认 `120`，防止无黑框远端命令挂死）
  - `EncryptedGitHubPAT`（Windows DPAPI `CryptProtectData` 加密后的 Base64 密文）

### 4.2 中英文国际化（`internal/i18n`）
- 启动注册 `mygo.App.SetLanguages("en", "zh-Hans")` 并自动匹配系统语言（`zh*` -> `zh-Hans`，其余 -> `en`）。
- 在 `main.go` 注入 `_ "github.com/egoist/mygo/locales/zh-Hans"`，使 MyGo 内置 DiffViewer、查找栏与右键编辑菜单同步中文化；支持运行时免重启切换。

### 4.3 多主题系统（`internal/theme`）
基于 **Onevra 语义主题（`source/theme`）** 输出统一 `AppTheme`，同步适配 Onevra 控件、MyGo `ui.Theme`、`editor.Theme`、8 色 DAG 泳道与语义色板（含评审状态色：未评审=灰/橙、已确认=绿、待定=琥珀黄、内容过期=红橙提示，以及 Divergent/冲突警示色）：

| 主题 ID | 显示名称（中 / EN） | 模式 | 背景 / 表面 / 强调色 |
| :--- | :--- | :--- | :--- |
| `system` | 跟随系统 / Follow System | 跟随系统 | 自动映射 JetBrains Light / Dark |
| `jetbrains-dark` | JetBrains 深色 / JetBrains Dark | Dark | `#1E1F22` / `#2B2D30` / `#3574F0` |
| `jetbrains-light` | JetBrains 浅色 / JetBrains Light | Light | `#F7F8FA` / `#FFFFFF` / `#3574F0` |
| `catppuccin-mocha` | Catppuccin Mocha | Dark | `#1E1E2E` / `#313244` / `#89B4FA` |
| `tokyo-night` | Tokyo Night | Dark | `#1A1B26` / `#24283B` / `#7AA2F7` |
| `nord` | Nord | Dark | `#2E3440` / `#3B4252` / `#88C0D0` |

Windows CJK 字体栈：UI `"Segoe UI, Microsoft YaHei UI"`，等宽 `"JetBrains Mono, Cascadia Mono, Consolas, Microsoft YaHei UI"` + `tnum`。

### 4.4 Jujutsu 原生引擎、原子快照读取与 DAG 算法（`internal/jj`）
- **无弹窗 + 防挂死进程执行**：
  - 所有 `jj` 命令统一附加 `--no-pager --color=never -R <repoPath>`，Windows 配置 `SysProcAttr{HideWindow: true}`。
  - 远端网络命令（`git fetch / push / clone`）自动注入非交互环境变量（`GIT_TERMINAL_PROMPT=0`、`GIT_SSH_COMMAND` 在无代理时加 `BatchMode=yes`）与可取消超时，避免需要密码输入时后台静默挂死，失败时展示清晰认证排查引导（如推荐使用 Git Credential Manager / `gh auth setup-git` / `ssh-agent`）。
- **核心防坑架构 1 — `--at-op` 原子只读刷新（彻底杜绝 `WatchFiles` 死循环）**：
  - 仅在用户主动刷新、外部工作副本变化或写命令执行前跑一次轻量快照操作获取当前 `op_id`（`jj op log --no-graph -n 1 -T 'id'`，工作区触发快照时省略 `--ignore-working-copy`）。
  - 随后的所有并发只读查询（`Log`、`Bookmarks`、`RevisionFiles`、`OpLog`、`Evolog`、`Diff`、`FileShowBytes`）**全部显式附加 `--at-op=<op_id>`**（隐含 `--ignore-working-copy`）：
    1. 绝不写入 `.jj/repo/op_heads`，彻底消除自触发 `WatchFiles` 的死循环；
    2. 保证同一帧刷新出的提交图、书签、文件树与 Diff 严格来自同一个原子快照。
- **核心防坑架构 2 — 展示用 `Change ID`，底层写/查命令一律传精确 `Commit ID`**：
  - UI 优先高亮 `Change ID`（Divergent 时追加 `/change_offset` 如 `qpvuntsm/0`），但所有传给 `jj` CLI 的目标参数（`describe` / `edit` / `abandon` / `diff` / `resolve` / `file show` 等）统一传递精确 `commit_id`，彻底规避 Divergent Change 报错与并发改写 TOCTOU 风险。
- **核心防坑架构 3 — 两阶段按需单文件 Diff（防大文件 OOM）**：
  - 选中提交或执行两记录对比时，第一阶段只拉轻量文件变更摘要（`RevisionFiles` / `DiffRangeFiles`）；
  - 用户点击某文件后，第二阶段才按单文件路径执行 `jj diff --at-op=<op> -r <commitID> --git -- <path>`（或 `--from <A> --to <B> -- <path>`），并施加输出字节上限保护（默认 2MB）。
- **结构化 JSONL 模板与全量原生命令**：
  - `Log` 模板字段：`change_id`, `change_id.shortest()`, `change_offset`, `commit_id`, `commit_id.shortest()`, `parents`, `description`, `author`, `mine`, `current_working_copy`, `working_copies`, `empty`, `conflict`, `immutable`, `divergent`, `root`, `local_bookmarks`, `remote_bookmarks`, `tags`。
  - 查询接口：`Log`、`Evolog`、`Bookmarks`、`RevisionFiles`、`DiffRangeFiles`、`DiffSingleFileGit`、`DiffRangeSingleFileGit`、`FileShowBytes`、`FileLog(path)`（单文件历史）、`FileAnnotate(rev, path)`（逐行归属）、`OpLog`、`OpShow`、`WorkspaceList`、`Remotes`、`Doctor(repoPath)`（检查 `user.name`/`user.email`、colocation 状态、stale working copy）。
  - 写命令接口：`New`（含多父合并）、`Edit`、`Describe`、`Commit`、`Squash`、`Split`（按勾选文件非交互拆分）、`Absorb`、`Rebase`、`Duplicate`、`Restore`、`Abandon`、`Resolve(rev, file, tool)`（`:ours` / `:theirs` / 外部三方工具）、`Bookmark*`、`WorkspaceAdd / Forget / UpdateStale`、`GitFetch / PushDryRun / Push / Clone / Init / Remote*`、`Undo / Redo / OpRestore`。
- **DAG 泳道算法（`graph.go`）**：纯 Go 拓扑泳道分配，GPU 渲染层使用 `p.Line`、`p.Fill`、`p.Stroke` 与三次贝塞尔采样 `p.StrokePolyline`。

### 4.5 常见文件格式预览、冲突跳转与文件追溯（`internal/preview` + `preview_view.go`）
统一复用于 **Log**、**Working Copy** 与 **Compare** 视图，顶部切换：`[Diff 源码差异]` | `[渲染预览]` | `[并排预览对比]` | `[逐行 Annotate]`：

| 文件类型 | 扩展名示例 | 预览实现方案 | 特色能力 |
| :--- | :--- | :--- | :--- |
| **Markdown** | `.md`, `.markdown`, `.mdx` | **Onevra 内置 GFM Markdown 渲染器**（通过 `jj file show -r <rev>` 按需加载历史版本相对路径图片） | 源码 Diff / 单侧渲染 / 双栏前后渲染对比 |
| **位图图片** | `.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`, `.bmp` | MyGo `ui.Image` / `ui.Bitmap` 原生解码 | 分辨率与体积变化、Before/After 并排对比、缩放切换 |
| **矢量图形** | `.svg` | MyGo `ui.ParseSVG` 原生矢量渲染 | 矢量并排对比 + 一键切回 XML 源码 Diff |
| **结构化数据** | `.json`, `.toml`, `.yaml`, `.yml` | `internal/preview` 美化格式化 + 只读语法高亮 | 源码 Diff / 格式化美化预览 |
| **源代码与冲突文件** | 40+ 语言 | `editor.DiffView` / `editor.View` + `preview/conflict.go` | Side-by-Side/Unified、词级差异、Hunk 导航、**冲突区块上/下跳转**、**逐行 Annotate（点击 Change ID 跳转提交）** |
| **二进制 / 超大文件** | 超过 `MaxPreviewBytes` (2MB) 或二进制 | 安全拦截防卡死：展示元信息卡片 + `mygo.Shell.OpenPath` 外部打开 / “强制加载” | 大小变化与状态对比 |

### 4.6 非本人修改评审标记与合并前提醒（`internal/review`）
1. **本人 / 非本人精准判定**：
   - `IsSelf(rev, aliases) = rev.Mine || matchEmail(rev.AuthorEmail, aliases)`（同时结合 `jj` 原生 `mine()` 与配置中的本人邮箱别名列表，解决跨工作/个人邮箱误判）。
   - 打开仓库时若 `JJ Doctor` 检测到未配置 `user.email`，立即在顶栏提示配置，避免误把所有提交判为非本人。
2. **三态评审、文件级已阅进度与数据结构**：
   ```go
   type Status string
   const (
       StatusUnreviewed Status = "unreviewed" // 未评审（非本人修改默认）
       StatusConfirmed  Status = "confirmed"  // 已确认
       StatusPending    Status = "pending"    // 待定
   )

   type Record struct {
       ChangeID         string            `json:"change_id"`              // 主关联键（跨 rebase 稳定）
       ReviewedCommitID string            `json:"reviewed_commit_id"`     // 评审时的 CommitID 快照（跳转/展示）
       ContentFingerprint string          `json:"content_fingerprint,omitempty"` // 变更内容指纹（`jj diff` 哈希），Stale 判定优先使用
       Status           Status            `json:"status"`                 // unreviewed | confirmed | pending
       Note             string            `json:"note"`                   // 变更级多行备注
       ReviewedFiles    map[string]bool   `json:"reviewed_files,omitempty"` // 文件级“已阅”勾选状态
       FileNotes        map[string]string `json:"file_notes,omitempty"`   // 可选：按文件路径附加备注
       Reviewer         string            `json:"reviewer"`               // 评审人
       UpdatedAt        time.Time         `json:"updated_at"`
   }
   ```
3. **内容变更过期检测（Stale Detection）**：
   - 优先比较 `ContentFingerprint`（`jj diff` 内容的哈希）：纯 rebase、仅修改描述等不改变内容变化的改写不再误报，只有实际内容变化才派生 **需重审（Stale）** 状态；旧记录该字段为空时回退比较 `ReviewedCommitID`。保留原备注并提供一键对比 `ReviewedCommitID ↔ currentCommitID` 精准查看增量改动。
4. **隔离持久化与报告导出**：
   - 存储于 `%AppData%\jjgo\reviews\<sha256(normalizedRepoPath)[:16]>.json`（零仓库污染）。
   - `ExportMarkdown` 支持一键复制或导出当前仓库的 Markdown 评审清单（汇总 Change ID、作者、状态、已阅文件数、备注）供团队沟通。
5. **合并前未评审拦截提醒（`MergeGuard`）**：
   - 覆盖入口：专用 **Merge（`jj new <target> <source>`）**、多选提交创建多父变更，以及合入他人提交的 `rebase`（`-r` / `-s` / `-b`）与 `squash --into` 对话框。DAG 拖拽改写与推进目标 Bookmark 尚未接入守卫。
   - 使用 Revset `(::<source> ~ ::<target>) & ~mine()` 拉取候选集（`target..source`，覆盖 source 的整条未合入链而非仅尖端），再结合 `SelfEmailAliases` 二次过滤掉本人别名邮箱提交，筛出所有 **`未评审`**、**`待定`** 或 **`内容已更新 (Stale)`** 的他人提交；候选超过 500 条时提示已截断。
   - 存在待处理项时拦截合并并弹出 Onevra 提醒对话框：展示数量统计与待处理清单，支持 **点击直达评审（含文件已阅与备注）**、**批量标为已确认** 或 **显式忽略提醒继续合并**。

### 4.7 GitHub 仓库导入（`internal/github`）与多项目监听（`internal/workspace`）
- **GitHub 导入**：优先静默探测本机 `gh auth token` + `gh api user`，回退支持手动 PAT（DPAPI 加密）；支持 `GET /user/repos` 与 `/search/repositories`，以及 HTTPS/SSH/`owner/repo` 克隆（默认 `--colocate`，流式进度，克隆完成自动打开新项目标签）。
- **多项目与监听**：每个 `ProjectState` 持有独立 `jj.Client`、独立 `review.Store`、当前原子 `opID`、递增 `refreshGen` 与 `mygo.WatchFiles` 监听 `.jj/repo/op_heads`（`HintsOnly: true, Debounce: 200ms`），通过 `win.Update(...)` 安全推送至主线程。

---

## 5. JJ 原生 + JetBrains 风格 UI 与交互设计（`internal/uiapp`）

### 5.1 主窗口布局结构

```text
+----------------------------------------------------------------------------------------------------------+
| [Repo A *main] [Repo B] [+]     [Fetch] [New] [Merge] [Push] [Undo] [对比] [Doctor] [主题] [中/EN] [⚙]   |
+----+------------------+-------------------------------------+--------------------------------------------+
|    | ▾ Bookmarks      | [搜索/Revset ▾] [评审筛选 ▾] [对比] | Commit 详情 + [未评审|已确认|待定] [导出MD]|
|日  |   ● main         | Graph | 摘要 / 徽章 / 评审 | 作者   | (若为 Divergent: [对比两分叉] [解决分叉])  |
|志  |   ○ feat/ui      |  ○    | [@] feat: 预览引擎 | 本人   |--------------------------------------------|
|    | ▾ Remote (origin)|  │    | [待定] fix: 接口   | alice  | [变更文件 (3/5已阅)] [演化 Evolog] [树/平] |
|工  |   ↗ main@origin  |  ├─○  | [未评审] feat: API | bob    |   [✓][M] README.md               +18 -4    |
|作  | ▾ Workspaces     |  │ │  | [冲突] merge work  | alice  |   [ ][!] conflict.go    [己方|对方|合并工具]|
|副  |   ⚙ default@     |  ├─╯  | [已确认] refactor  | alice  |============================================|
|本  |   ⚙ review@      |       | (支持拖拽行改写)   |        | [Diff | 渲染预览 | 并排预览 | Annotate]    |
|    | ▾ Tags           |       |                    |        |   editor.DiffView / Onevra Markdown /      |
|对  |   🏷 v0.1.0      |       |                    |        |   Image / SVG / 冲突跳转 / 逐行归属        |
|比  |                  |       |                    |        |                                            |
|    |                  |       |                    |        |                                            |
|操  |                  |       |                    |        |                                            |
|作  |                  |       |                    |        |                                            |
+----+------------------+-------------------------------------+--------------------------------------------+
| 📁 D:\repo\demo | @ qxvkz... | 1 冲突 | 2 未评审 | [>_ JJ 控制台]              | WS: default@ | main ▾ |
+----------------------------------------------------------------------------------------------------------+
```

### 5.2 四大核心视图（`Alt+1` ~ `Alt+4`）与关键交互
1. **Log（提交图与评审视图，`Alt+1`）**：
   - 左栏：Bookmarks / Remote Bookmarks / **Workspaces** / Tags 树（支持切换、创建、重命名、跟踪、推进与危险确认删除）。
   - 中栏：搜索框 + Revset 预设 + **评审筛选器** + 支持多选与 **拖拽改写（Drag & Drop Rebase / Squash / Compare / Merge）** 的虚拟化 GPU DAG 表格。选中 2 条记录时浮现“对比选中的 2 条记录”与“多父合并 (`jj new A B`)”快捷条；遇到 `stale working copy` 时顶栏浮现一键修复横幅。
   - 右栏：元信息 + **评审条（未评审/已确认/待定 + 多行备注 + Markdown 导出）** + Divergent 引导条 + Tab（变更文件树含文件级“已阅”勾选与右键「文件历史 / Annotate / 冲突解决」 | `Evolog` 演化历史）+ 通用 Diff/预览/Annotate 面板。
2. **Working Copy（`@` 工作副本视图，`Alt+2`）**：
   - 展示当前 `@` 变更与冲突文件（冲突文件行内直接提供 `采用己方 :ours`、`采用对方 :theirs`、`调用外部合并工具`、`在编辑器打开`）；勾选文件可执行 `Split` / `Squash` / `Restore`；配备 `Describe`、`Commit`、`New Empty Change`、`Absorb` 原生操作组与全高度 Diff/预览区。
3. **Compare（任意记录对比视图，`Alt+3`）**：
   - 双端 `From` / `To` 模糊选择器 + `[⇄ 交换方向]`，支持任意 Commit/Change/Bookmark/Tag/Revset/Evolog 快照对比，左侧变更文件树，右侧 Diff / 渲染预览 / 并排预览对比。
4. **Operations（JJ 操作日志与时间旅行，`Alt+4`）**：
   - `jj op log` 时间线 + `Undo` / `Redo` + `jj op show` 详情 + 危险确认按钮 **“恢复到此操作点 (`jj op restore`)”**。

### 5.3 快捷键映射
| 快捷键 | 动作 |
| :--- | :--- |
| `Ctrl+K` | 聚焦 Working Copy (`@`) 说明/提交区 |
| `Ctrl+T` | 执行 `jj git fetch` |
| `Ctrl+Shift+K` | 打开 Push 预览对话框 |
| `Ctrl+N` | 基于当前选中变更开启新变更（`jj new`） |
| `Ctrl+M` | 打开 Merge 合并对话框（自动触发未评审检查） |
| `Ctrl+D` | 在 Log 中选中 2 条记录时直接进入 Compare 对比视图 |
| `Ctrl+Z` / `Ctrl+Y` (`Ctrl+Shift+Z`) | 执行 `jj undo` / `jj redo` |
| `Ctrl+Shift+A` 或 `Ctrl+P` | 打开 Onevra 全局模糊命令面板 |
| `F5` | 手动触发工作区快照并原子刷新当前仓库 |
| `Alt+1` / `Alt+2` / `Alt+3` / `Alt+4` | 切换 Log / Working Copy / Compare / Operations 视图 |

### 5.4 危险操作确认规范
统一经由 Onevra `AlertDialog` / 警示 `Dialog` 确认（**默认焦点在取消按钮**，展示受影响对象与完整 `jj` 命令预览）：
- `jj abandon <commit_id>`、`jj restore`（单文件/全部）、`jj bookmark delete`、`jj bookmark forget`、`jj workspace forget`、`jj op restore <opID>`、`jj git push --deleted`。

---

## 6. 按主次功能划分的里程碑路线图

采用 **垂直功能切片（Vertical Slice）+ 优先级分级** 策略推进：每个里程碑均产出可独立编译运行、可实机验证的桌面端增量版本，优先交付 **P0 核心可用闭环** 与 **P1 日常主力/核心差异化功能**，再迭代 **P2/P3 进阶增强与体验打磨**。

### 6.1 优先级分级定义
| 级别 | 定位 | 说明 |
| :--- | :--- | :--- |
| **P0（核心必备）** | 最小可用闭环（MVP） | 缺一不可的基础能力，跑通“打开仓库 → 看图看 Diff → JJ 日常修改 → 危险操作确认”完整闭环 |
| **P1（主要功能）** | 日常主力 & 核心特色 | 支撑多项目协作、Bookmark 管理、操作时间旅行、任意对比、格式预览、非本人评审拦截与 GitHub 导入 |
| **P2（次要增强）** | 复杂场景排障 & 效率 | 冲突原地处理、Divergent 分叉引导、JJ Doctor 诊断、文件历史/Annotate、Evolog、多工作区 |
| **P3（锦上添花）** | 极致交互打磨 | DAG 拖拽改写、评审报告导出、全局命令面板补全与发布级回归打磨 |

---

### 6.2 分阶段里程碑详细规划

#### Milestone 1（P0 — 核心可用闭环 MVP）
> **目标**：打造第一个可日常打开本地 JJ 仓库看历史、看差异、做基础提交与撤销的纯原生 Windows 桌面版。

- **主要功能（P0）**：
  - **框架与基础底座**：引入 `github.com/oneo-me/onevra/source@latest` 并核对 `mygo v0.11.0` 兼容；搭建 Onevra `shells/plain` 主壳、配置文件原子读写（`internal/config`）、中英文双语自动适配系统语言与热切换（`internal/i18n` + `locales/zh-Hans`）、基础主题（跟随系统 / JetBrains Dark / JetBrains Light）。
  - **JJ 核心引擎（含三大防坑底座）**：Windows 无黑框 `Runner`、`--at-op` 原子只读刷新、`commit_id` 精确定址、两阶段单文件按需 Diff、纯 Go DAG 泳道算法。
  - **Log 基础视图**：虚拟化 GPU DAG 提交图表格、基础搜索/Revset 预设、变更文件树（`ui.Outline`）与 `editor.DiffView`（Side-by-Side / Unified）。
  - **Working Copy (`@`) 基础视图**：查看 `@` 改动、编写说明并执行 `Describe`、`Commit`、`New`、`Edit`、`Restore`、`Abandon`、`Undo` / `Redo`。
  - **安全与透明底座**：统一危险操作确认框（先接入 `abandon` / `restore`）、打开本地目录（含普通 Git 仓库一键 `jj git init --colocate`）、底部可折叠 JJ 命令日志控制台。
- **阶段验收出口（DoD）**：`go build -tags mygo_nowebview .` 成功运行；打开任意本地仓库可流畅浏览 DAG 与单文件 Diff、完成基础 JJ 修改与撤销；无黑框闪烁；核心单测与 `go tool mygo vet .` 通过。

---

#### Milestone 2（P0 / P1 — 多项目协作、Bookmark 管理、历史整理与时间旅行）
> **目标**：升级为可完全替代命令行完成日常多仓库开发、分支/书签管理与远端同步的主力工具。

- **主要功能（P0/P1）**：
  - **多项目同时管理**：顶部多项目标签栏、独立视图状态隔离与持久化、基于 `mygo.WatchFiles` 监听 `.jj/repo/op_heads` 自动防抖刷新。
  - **Bookmark 书签管理与切换**：左侧 Bookmarks / Remotes / Tags 树、顶/底栏 JetBrains 风格快速切换弹窗（默认 `jj new <bm>`，右键 `jj edit <bm>`）、创建 / 移动（`set` / `advance`）/ 重命名 / 跟踪 / 取消跟踪 / 删除与遗忘（接入危险确认）。
  - **远端同步与推送预览**：`jj git fetch`、JetBrains 风格 Push 预览对话框（`--dry-run` 预检、`--allow-new`、`--deleted` 危险确认）、Windows 非交互远端认证防挂死与超时提示。
  - **JJ 历史整理核心**：`Squash`（整变更及按文件勾选压缩）、`Split`（按勾选文件非交互拆分）、`Rebase`、`Duplicate`、`Absorb`。
  - **Operations 时间旅行视图**：`jj op log` 虚拟化时间线、`jj op show` 详情与 `jj op restore`（接入危险确认）。
- **次要功能（P1）**：
  - **补全全部 6 套主题**：新增 Catppuccin Mocha、Tokyo Night、Nord 及设置弹窗实时预览切换。
- **阶段验收出口（DoD）**：同时打开 2+ 仓库并验证外部终端改动自动同步；完整跑通 Fetch → 历史整理（Squash/Split/Rebase）→ Bookmark 切换推送 → Op Restore 回滚全流程，零 `WatchFiles` 死循环。

---

#### Milestone 3（P1 — 核心特色：任意记录对比、常见格式预览与非本人评审拦截）
> **目标**：落地本项目区别于普通 Git/JJ 客户端的三大核心差异化能力。

- **主要功能（P1）**：
  - **任意两次记录对比（Compare 视图）**：Log 表格支持 `Ctrl+Click` 选中任意 2 条记录一键进入对比、右键“设为对比基准”、独立 Compare 视图自由挑选任意两 Revision/Bookmark/Tag/Revset 与 `[⇄ 交换方向]`。
  - **常见文件格式原生预览（`internal/preview` + `preview_view.go`）**：统一提供 `[Diff 源码]` / `[渲染预览]` / `[并排预览对比]` 切换，支持 **Markdown**（Onevra GFM 渲染器 + 按 `rev` 读取相对路径图片）、**位图图片**（PNG/JPG/WebP/GIF/BMP）、**SVG 矢量图**、**JSON/TOML/YAML 格式化** 与 >2MB/二进制大文件保护。
  - **非本人修改三态评审与合并拦截（`internal/review`）**：
    - 基于 `mine()` + `SelfEmailAliases` 精准识别非本人修改；
    - 三态切换（**未评审 / 已确认 / 待定**）、多行变更备注、文件级“已阅”勾选进度、基于内容指纹的变更过期（Stale）自动重审提示（纯 rebase/改描述不误报）、`%AppData%\jjgo\reviews\` 零仓库污染存储；
    - **合并前提醒（`MergeGuard`）**：在专用 Merge（`jj new <target> <source>`）、多选合并及整合他人变更的 Rebase/Squash 前，通过 Revset `(::<src> ~ ::<dst>) & ~mine()` 拦截并弹出待评审清单（支持直达评审、批量确认、显式忽略继续）。
- **阶段验收出口（DoD）**：实测任意两提交对比与 `.md`/图片双栏预览；使用不同邮箱构造他人提交，验证三态流转、备注持久化、修改后 Stale 过期识别及合并前强制提醒拦截全部通过单测与 UI 测试。

---

#### Milestone 4（P1 / P2 — GitHub 仓库导入与实战排障能力）
> **目标**：完善从零拉取远程项目到处理复杂协作异常（冲突、分叉、环境缺失）的全周期体验。

- **主要功能（P1）**：
  - **GitHub 仓库导入（`internal/github`）**：URL / `owner/repo` 直接克隆 + 个人 GitHub 仓库列表浏览与搜索（优先自动探测本机 `gh` CLI 登录态，支持 Windows DPAPI 加密 PAT 回退），流式显示 `jj git clone --colocate` 进度并自动打开新项目标签。
- **次要/排障功能（P2）**：
  - **可视化冲突解决（`jj resolve`）**：冲突文件行内一键 `:ours` / `:theirs`、调用外部三方合并工具、外部编辑器打开、预览区 JJ 冲突区块上/下跳转。
  - **Divergent Change 引导**：展示 `/change_offset`、顶栏警示条一键跳转 Compare 对比两分叉版本、一键保留/丢弃另一分叉。
  - **JJ Doctor 仓库健康诊断与 Remote 管理**：检测 `user.name`/`user.email` 缺失（防止 `mine()` 失效）、可视化增删改查 Git Remote。
- **阶段验收出口（DoD）**：实测通过 `gh` 与 PAT 导入克隆 GitHub 仓库；构造冲突与 Divergent 提交，验证全图形化处理闭环。

---

#### Milestone 5（P2 / P3 — 高级 JJ 特性、效率打磨与发布级质量验收）
> **目标**：补齐高级开发者高频效率工具与发布前全面测试验收（可按实际需求优先级灵活裁剪）。

- **次要功能（P2）**：
  - **单变更演化历史（`Evolog`）**：Log 右栏 `Evolog` Tab 浏览单条 Change 历次演化，支持任选两快照进入 Compare（并打通评审 Stale 过期后一键对比增量）。
  - **单文件历史与逐行追溯**：右键文件查看 `jj log <path>` 与 `jj file annotate`（点击行归属 `Change ID` 跳转对应提交）。
  - **同仓库多工作区（`jj workspace`）**：提交图展示多 Workspace `@` 徽章、侧栏 Workspace 管理、`stale working copy` 一键 `jj workspace update-stale` 修复。
- **锦上添花与验收打磨（P3）**：
  - **高效交互增强**：Onevra 全局模糊命令面板（`Ctrl+Shift+A` / `Ctrl+P`）、完整快捷键体系、评审进度一键导出 Markdown 清单、DAG 提交图拖拽改写（Drag & Drop Rebase / Squash / Compare / Merge）。
  - **发布级质量门禁**：补齐 `ui.NewTester` 关键路径无头 UI 回归测试，全量通过 `go test -race ./...`、`go tool mygo vet .` 与 `-tags mygo_nowebview` 生产构建验收。
- **阶段验收出口（DoD）**：全部自动化测试与静态检查 100% 通过，完成第 7.2 节实机验收清单全部条目。

---

## 7. 验证策略

### 7.1 自动化检查命令
```powershell
# 1. 核心模块单测 + 真实 jj 集成测试（含竞态检测）
go test -v -race ./internal/config/... ./internal/i18n/... ./internal/theme/... ./internal/jj/... ./internal/review/... ./internal/preview/... ./internal/github/... ./internal/workspace/...

# 2. MyGo 无头 UI 回归测试
go test -v ./internal/uiapp/... .

# 3. MyGo UI 生命周期静态检查（防止跨帧缓存 ui.Element / *ui.Context）
go tool mygo vet .

# 4. 纯原生 Windows 构建（无 WebView2）
go build -tags mygo_nowebview -o build/jjgo.exe .
```

### 7.2 重点验收场景
- **JJ 原生流与高级场景**：`Describe` / `Commit` / `New` / `Edit` / `Squash` / `Split` / `Absorb` / `Evolog` / `Op Restore`；人为制造冲突验证 `:ours`/`:theirs`/冲突区块跳转；制造 Divergent Change 验证偏移号展示与一键对比；多 Workspace 展示与 `update-stale` 修复。
- **任意对比与文件追溯**：`Ctrl+Click` 任意两条记录对比、手动输入 Revset 对比、方向互换、右键单文件历史与逐行 Annotate 跳转。
- **常见格式预览**：`.md` 渲染与双栏前后预览对比（含相对路径图片按指定 `rev` 读取）、`.png`/`.svg`/`.json` 原生预览、>2MB 大文件保护不卡顿。
- **非本人评审与合并拦截**：不同邮箱提交自动识别为未评审、本人邮箱别名不误判、文件已阅进度与多行备注持久化（零仓库污染）、内容变更后 `CommitID` 过期自动标为需重审、导出 Markdown 评审报告、合并前未评审强制拦截提醒。
- **稳定性与防坑验证**：连续后台刷新零 `WatchFiles` 死循环、多项目流畅切换、6 套主题与中英文免重启热切换、GitHub `gh`/PAT 导入、远端认证失败快速超时不挂死、全程无黑色 CMD 窗口闪烁。

---

## 8. 工程注意事项与防坑铁律

1. **原子只读刷新铁律（防死循环）**：后台并发读取 `Log`/`Bookmarks`/`Diff`/`OpLog`/`Evolog` 必须携带当前 `--at-op=<op_id>`（隐含 `--ignore-working-copy`），绝不在只读刷新中隐式触发工作副本快照。
2. **展示 `Change ID`、命令传 `Commit ID`**：面向用户优先显示 `Change ID`（Divergent 时带 `/offset`），但所有底层 `jj` CLI 目标参数统一传 `commit_id`，规避 Divergent 报错与并发改写 TOCTOU 风险。
3. **两阶段单文件 Diff（防大提交卡死）**：严禁对整条提交直接拉全量 `--git` patch；必须先拉文件列表，点击单文件后再按路径按需加载并设字节上限保护。
4. **Windows 无黑框远端认证防挂死**：`HideWindow: true` 下远端命令必须设置 `GIT_TERMINAL_PROMPT=0` 与 SSH 非交互参数并配超时，遇到认证失败及时中断并提示使用 GCM / `gh` / `ssh-agent`。
5. **Onevra 版本对齐与 MyGo 生命周期**：实施首步执行 `go get github.com/oneo-me/onevra/source@latest` 后须先核对其 `mygo` 版本及 `shells/plain`、`theme`、`components`、`icons/lucide` 签名；严禁在 struct/goroutine 中持有 `ui.Element` 或 `*ui.Context`，每次改动后运行 `go tool mygo vet .`。
6. **Markdown 历史相对图片与 Immutable 防护**：预览历史版本 `.md` 的相对路径图片须通过 `jj file show -r <commitID>` 加载；对 `immutable` 提交禁用改写操作，但完整保留查看 Diff/预览、任意对比、Annotate 与非本人评审能力。
