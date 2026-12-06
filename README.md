# jjgo

基于 Go、[MyGo](https://github.com/egoist/mygo) 与 [Onevra](https://github.com/oneo-me/onevra) 构建的跨平台原生 **Jujutsu (`jj`)** 桌面客户端。

![jjgo 主界面预览](docs/images/screenshot-main.png)

---

## 核心特性

- **提交图与 Revset 筛选**
  - 可视化提交 DAG，展示 Change ID 并以强调色标出最短唯一前缀，同时展示 Commit ID、作者、工作区、书签、标签与冲突/不可变状态；**当前工作区（`@`）**采用高对比度胶囊徽章、左侧强调竖条与节点光环高亮展示，选中行采用半透明柔和底色与高对比文字，不遮挡 DAG 线条与字段信息。
  - **不可变（`immutable`）与根提交**在图谱中使用锁定方标节点、锁头图标与整行灰化显示，一眼区分只读历史与可编辑变更；详情卡片支持一键复制 Change ID 与 Commit ID。
  - 内置 `all()`、`mine()`、`conflicts()` 等常用 Revset 预设与即时筛选搜索（`Ctrl+F` 快捷聚焦）。
  - 支持在日志图中将节点（或已多选的节点）拖放到另一个节点上，选择执行 `rebase`（`-r` / `-s`）、插入前后（`-A` / `-B`）、`squash` 或多父合并（按 `Esc` 取消）；多选 2 个及以上节点后可通过横幅或 `Ctrl+M` 创建 N 父合并。
- **多工作区（Workspaces）全生命周期管理**
  - 侧边栏「工作区」、提交图节点芯片与底部状态栏同步展示仓库所有 `jj` 工作区；支持直接从工具栏、任意书签右键菜单、提交图节点右键菜单或全局命令面板新建工作区（`jj workspace add`）。
  - 支持在独立标签页打开工作区目录、跳转到对应工作副本提交，以及删除非默认工作区（严格禁止删除 `default` 与当前正在浏览的工作区）；遇到旧版 `jj` 缺少 `workspace remove` 时自动回退执行 `jj workspace forget` 并弹窗引导手动清理磁盘目录。
- **工作副本与变更操作**
  - 支持 `describe`、`commit`、`new`、`edit`、`squash`、`split`（支持按文件勾选拆分）、`rebase`、`duplicate`、`absorb`、`restore`、`abandon`。
  - 危险操作统一弹出二次确认框并展示将执行的 `jj` 命令预览。
- **书签、合并标签管理、远端同步与操作时间旅行**
  - 左侧书签栏按 `/` 分层展示（如 `feat/ui/...`），支持展开/折叠目录、单击轻量秒级筛选该书签到根的祖先图谱、右键管理书签，并在顶栏提供快速书签切换器与仓库诊断（JJ Doctor）入口。
  - 侧边栏「标签」分组将同名**本地标签与远程标签合并为单行展示**，通过 **本地 / 远程 / 本地+远程（已同步/未同步）/ 本地已删除** 徽章直观区分来源与同步状态；支持按远端名筛选、通过 Push 对话框 `-t` 单选或批量推送标签到远端，以及在右键菜单按远端逐一跟踪（`jj tag track`）或取消跟踪（`jj tag untrack`）。
  - 默认隐藏纯本地 Git 共存产生的 `@git` 虚拟追踪引用，仅展示真实配置的远端（可在「偏好设置 → Jujutsu 配置」中按需开启显示）。
  - Push 对话框内置 `jj git push --dry-run` 实时预览；非交互式远端超时与凭据提示。
  - 完整 `jj op log` / `op show` 操作历史视图，支持 `undo`、`redo` 与 `jj op restore` 时间旅行恢复。
- **Windows 融合标题栏、多项目标签页与外部变更监听**
  - 融合式 Windows 标题栏左上角集成专属应用图标、应用菜单、偏好设置直达按钮与多项目标签页，支持空白区域拖拽与双击最大化；自动监听 `.jj/repo/op_heads` 在外部终端执行 `jj` 后增量刷新。
  - 支持打开本地仓库、导入 GitHub 仓库、初始化空目录（`jj git init`），打开仅含 `.git` 的纯 Git 仓库时自动引导 `jj git init --colocate`。
- **任意版本对比与文件渲染预览**
  - 支持任意两次提交/书签/Revset 对比，提供 Split / Unified Diff 以及 Markdown、结构化文本、SVG、位图的渲染与并排预览。
  - 右键点击文本差异上方的注解提示，选择「显示逐行归属信息」，在差异左侧与代码同一行查看 **Change ID、修改人、修改时间**，并支持在右键菜单或偏好设置中自由勾选展示字段。旧侧为多父合成版本时仅显示有实际版本的一侧。
- **工作区文件管理**
  - 从日志左侧「文件」切换，或按 `Alt+5`（支持 `Ctrl+S` 快捷保存）。可新建文件/文件夹、在同一工作区中复制粘贴、复制绝对路径、打开所在文件夹或用系统编辑器打开（Windows 没有编辑关联时回退到记事本）。
- **6 分页偏好设置、全局命令面板与控制台**
  - 点击左上角齿轮图标或按 `Ctrl+,` 打开双栏 **6 分页偏好设置**（外观、字体、Jujutsu 配置、集成与安全、键盘快捷键、关于），支持主题视觉卡片（跟随系统、JetBrains Dark/Light、Catppuccin Mocha、Tokyo Night、Nord）、界面/等宽字体与字号定制、全局缩放、列表行高密度、直接读写 `jj config` 以及实时预览与取消回滚。
  - 支持 `Ctrl+Shift+A` / `Ctrl+P` 打开 **全局模糊命令面板**，快速搜索并执行视图跳转、仓库切换、JJ 操作、书签切换、主题与语言切换。
  - 底部可折叠 JJ 命令控制台记录关键操作的耗时、退出码与输出，右上角浮层 Toast 展示操作完成提示。

---

## 环境要求

- **Go**：`1.27+`（参见 [go.mod](go.mod)）
- **Jujutsu (`jj`)**：`0.47+`（需在 `PATH` 中或在设置里指定路径）
- **Git**：用于远端操作及纯 Git 仓库检测

---

## 快速开始

仓库内置了 [Makefile](Makefile)，常用命令如下：

```powershell
# 开发模式直接运行
make run
# 或：go run -tags mygo_nowebview .

# 构建二进制到 build/jjgo(.exe)
make build

# 构建无控制台窗口的 Windows GUI 程序
make build-gui

# 通过 mygo 工具链生成原生平台产物
make package

# 构建 GitHub Release 发布产物（安装包 + 便携压缩包 + SHA256SUMS，输出到 build/release/）
make release
# 可选覆盖版本号或目标平台：make release VERSION=0.4.0 PLATFORM=windows/amd64
# 仅构建便携压缩包与校验和（跳过 Windows NSIS 安装包）：
make release-portable
```

从使用旧应用标识的 Windows 安装包升级时，先卸载旧安装，再运行新安装包。安装版配置继续使用 `jjgo` 用户配置目录。

### 运行测试与静态检查

```powershell
# 全部测试
make test
# 或：go test ./...

# 分类测试
make test-core   # config / i18n / theme / preview / workspace
make test-jj     # jj CLI 集成测试
make test-ui     # 无头 UI 回归测试

# MyGo 静态检查 + 测试 + 构建
make check
```

---

## 图谱右键与节点拖放操作

右击提交选择**变基**，会把当前工作副本 `@` 的改动重放到该提交之上。右键选择的节点是目标，不是被变基的对象。变基需要确认，并可能产生冲突。右击任意变更也可直接基于该版本**新建工作区**或**创建/推送/删除标签**。

在日志图中将单个或已多选的可变提交拖放到另一个目标提交上（按 `Esc` 取消，靠近边缘自动滚动；不可变与根提交禁止作为拖出源），松手后会弹出「拖放操作」弹窗（记住会话内上次选择、预览完整 `jj` 命令并接入评审守卫），可选 6 种操作：

- **移到目标之上（作为子节点）**：`jj rebase -r <源> -o <目标>`（仅移动所选，后代留在原位）
- **连同后代一起移到目标之上**：`jj rebase -s <源> -o <目标>`
- **插入到目标之后**：`jj rebase -r <源> -A <目标>`（目标原有子节点改挂到所选之下）
- **插入到目标之前**：`jj rebase -r <源> -B <目标>`（要求目标为可变提交）
- **压缩进目标**：`jj squash --from <源> --into <目标>`（默认 `-u` 使用目标描述，要求目标为可变提交）
- **与目标创建多父合并**：`jj new <目标> <源…>`（目标为第一父节点，支持不可变目标）

选中 2 条提交时顶部显示对比与合并横幅，选中 3 条及以上时显示 N 父合并横幅；按 `Ctrl+M` 均可打开合并对话框，支持通过 `×` 移除额外父节点并预览 `jj new` 命令（和冲突详情中的「解决冲突…」不同）。

## 仓库侧栏

顶部 `+` 可打开本地仓库或导入 GitHub 仓库。日志视图的左侧可在「书签」和「文件」之间切换，切换不会丢弃未保存的文件草稿。「工作区」分组支持查看所有工作区、新建/删除工作区并在新标签页打开；「书签」分组单击可选中或取消，不需要按修饰键，视图会复用当前操作快照轻量刷新并展示所选书签到根的祖先路径（清除筛选后恢复先前的日志搜索）；「标签」分组将同名本地与远程标签合并为同一行，清晰标识「本地」「远程」「本地+远程」与「未同步」状态，并支持一键推送到远端及按远端跟踪/取消跟踪。

## 操作历史与 JJ 控制台

进入「操作历史」（`Alt+4`），选中一条操作后使用右侧详情中的按钮，也可以直接右击该操作：

- **恢复到此操作点**（`jj op restore`）：将本地仓库恢复到该操作结束时的状态，相当于回滚该点之后的操作。
- **撤销此操作**（`jj op revert`）：只反向应用所选操作，不整体回滚后续操作；可能产生冲突。

两项操作都需要确认，不会撤销远端服务器上的变更。JJ 控制台只记录关键操作，以及简短的结果或错误；查询和预演不记入日志。常用变更操作优先使用 Change ID。控制台里的 Change ID 使用 JJ 计算的最短唯一前缀；需要精确指定某个版本时（例如分歧变更），命令仍使用 Commit ID，控制台会在可解析时同时标出对应的 Change ID。

## 常用快捷键

| 快捷键 | 功能 |
|---|---|
| `Alt+1` / `Alt+2` / `Alt+3` / `Alt+4` / `Alt+5` | 切换日志图 / 工作副本 / 对比 / 操作历史 / 工作区文件视图 |
| `Ctrl+Shift+A` / `Ctrl+P` | 打开全局模糊命令面板 |
| `Ctrl+,` | 打开偏好设置 |
| `Ctrl+F` | 在日志视图中聚焦搜索/Revset 输入框 |
| `Ctrl+S` | 在文件视图中保存当前编辑的文件 |
| `Ctrl+K` | 切换到工作副本视图 |
| `Ctrl+N` | 基于当前选中提交新建变更 (`jj new`) |
| `Ctrl+M` | 图谱选中两个及以上提交后，打开创建多父合并提交对话框 |
| `Ctrl+D` | 对比已选中的两条记录或对比基准 |
| `Ctrl+T` | 抓取全部远端更新 (`jj git fetch --all-remotes`) |
| `Ctrl+Shift+K` | 打开推送对话框 (`jj git push`) |
| `Ctrl+Z` | 撤销上一步操作 (`jj undo`) |
| `Ctrl+Y` / `Ctrl+Shift+Z` | 重做操作 (`jj redo`) |
| `F5` | 刷新当前仓库状态 |

---

## 数据与评审存储

- **便携式本地数据**：配置、缓存、日志位于可执行文件同级的 `data/` 目录（使用 `go run` 时位于当前工作目录的 `data/`）；`data/config.json` 保存应用偏好和已打开项目状态。
- **旧评审记录迁移**：打开仓库时，将旧版 `data/reviews/<repo_hash>.json` 中的记录合并到仓库引用。迁移成功后，旧文件改名为 `<repo_hash>.json.migrated` 留作备份；新安装不创建本地评审目录。
- **单独推送评审**：在日志的评审筛选栏点击「推送评审记录」，向 `origin`（若不存在则用第一个可用远端）拉取并合并评审记录，再推送 `refs/jjgo/review`。这个操作不推送代码。
- **随代码推送评审**：jjgo 的推送对话框默认勾选「同时推送评审记录」，勾选时须明确选择远端；如需使用 JJ 的默认远端，可为本次推送取消勾选。代码推送成功后，评审记录才会与所选远端合并并推送；评审失败不影响已成功推送的代码。单独在命令行运行 `jj git push` 不会推送评审引用。

### 查看评审记录明文

`refs/jjgo/review` 会在目标仓库首次保存、迁移或同步评审记录时按需创建，数据以 Git 对象形式存放在 `jj git root` 指向的仓库 Git 目录中，不会检出到工作区目录，也不会产生代码改动。**不要在 JJ 工作副本中执行 `git checkout refs/jjgo/review`**（否则会清空工作区代码并触发误删快照），可通过以下 3 种安全方式查看明文内容：

1. **使用只读 Git 命令查看（推荐，零副作用）**：
   在目标仓库根目录执行（非 colocated 仓库可通过 `--git-dir` 指定 `jj git root` 的输出路径）：
   ```powershell
   # 查看当前仓库实际 Git 目录
   jj git root

   # 列出所有评审 JSON 文件路径
   git ls-tree -r --name-only refs/jjgo/review

   # 查看某条评审记录的完整 JSON 内容
   git show refs/jjgo/review:<reviewerKey>/<ChangeID>.json

   # 查看评审记录的变更历史
   git log --stat refs/jjgo/review
   ```
2. **导出到临时目录在文件管理器中浏览**：
   ```powershell
   mkdir C:\temp\jjgo-reviews
   git archive refs/jjgo/review | tar -x -C C:\temp\jjgo-reviews
   ```
   导出后即可在 `C:\temp\jjgo-reviews\<reviewerKey>\<ChangeID>.json` 直接查看所有明文文件。
3. **在 jjgo 界面导出 Markdown 汇总**：
   在任意非本人提交右侧的评审面板标题栏点击导出（复制）图标，即可将当前日志中所有非本人提交的评审状态、已阅文件数和备注汇总复制到剪贴板。

---

## 目录结构

```text
.
├── main.go                 # 程序入口与窗口初始化
├── Makefile                # 构建、测试与静态检查脚本
├── mygo.json               # MyGo 应用打包配置
├── resources/              # 专属应用图标（PNG/SVG）与 Go embed 导出
├── docs/                   # GitHub Pages 官网静态站点
├── internal/
│   ├── config/             # 便携路径与配置持久化
│   ├── github/             # GitHub 仓库浏览与克隆集成
│   ├── i18n/               # 中/英文本地化词条
│   ├── jj/                 # jj CLI 封装、配置读写、命令日志与提交图构建
│   ├── preview/            # 文件类型检测与结构化/图片预览
│   ├── review/             # Git 评审存储、旧数据迁移与 MergeGuard
│   ├── theme/              # 主题预设、排版字体与颜色映射
│   ├── uiapp/              # MyGo + Onevra 界面视图、设置弹窗、命令面板与交互逻辑
│   └── workspace/          # 多项目状态管理与 op_heads 文件监听
└── test-repos/             # 本地示例仓库与隔离主项目构建的 go.mod
```
