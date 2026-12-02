# jjgo

基于 Go、[MyGo](https://github.com/egoist/mygo) 与 [Onevra](https://github.com/oneo-me/onevra) 构建的跨平台原生 **Jujutsu (`jj`)** 桌面客户端。

---

## 核心特性

- **提交图与 Revset 筛选**
  - 可视化提交 DAG，展示 ChangeID、CommitID、作者、书签、标签与冲突/不可变状态。
  - 内置 `all()`、`mine()`、`conflicts()` 等常用 Revset 预设与即时筛选搜索。
- **工作副本与变更操作**
  - 支持 `describe`、`commit`、`new`、`edit`、`squash`、`split`（支持按文件勾选拆分）、`rebase`、`duplicate`、`absorb`、`restore`、`abandon`。
  - 危险操作统一弹出二次确认框并展示将执行的 `jj` 命令预览。
- **书签、远端同步与操作时间旅行**
  - 在左侧书签栏创建、移动、推进、重命名、跟踪/取消跟踪、删除与遗忘书签，或右键切换到指定书签。
  - Push 对话框内置 `jj git push --dry-run` 实时预览；非交互式远端超时与凭据提示。
  - 完整 `jj op log` / `op show` 操作历史视图，支持 `undo`、`redo` 与 `jj op restore` 时间旅行恢复。
- **多项目标签页与外部变更监听**
  - 同时打开多个仓库标签页并各自保留视图/布局状态，自动监听 `.jj/repo/op_heads` 在外部终端执行 `jj` 后增量刷新。
  - 打开仅含 `.git` 的纯 Git 仓库（包括嵌套在 JJ 仓库内的纯 Git 目录）时自动引导 `jj git init --colocate`。
- **任意版本对比与文件渲染预览**
  - 支持任意两次提交/书签/Revset 对比，提供 Split / Unified Diff 以及 Markdown、结构化文本、SVG、位图的渲染与并排预览。
- **主题、双语与命令控制台**
  - 在右上角「设置」中选择主题（跟随系统、JetBrains Dark、Catppuccin Mocha、Tokyo Night、Nord 等）和中/英文。
  - 底部可折叠 JJ 命令控制台记录关键操作的耗时、退出码与输出，不记录查询。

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

# 通过 mygo 工具链打包
make package
```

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

## 图谱右键操作

右击提交选择**变基**，会把当前工作副本 `@` 的改动重放到该提交之上。右键选择的节点是目标，不是被变基的对象。变基需要确认，并可能产生冲突。

创建双亲合并提交的入口仅在图谱选中两个提交时显示，和冲突详情中的「解决冲突…」不同。

## 仓库侧栏

顶部 `+` 可打开本地仓库或导入 GitHub 仓库。日志视图的左侧可在「书签」和「文件」之间切换，切换不会丢弃未保存的文件草稿。单击书签可选中或取消，不需要按修饰键；图谱显示所选书签到根的祖先路径。清除筛选后恢复先前的日志搜索。

## 操作历史与 JJ 控制台

进入「操作历史」（`Alt+4`），选中一条操作后使用右侧详情中的按钮，也可以直接右击该操作：

- **恢复到此操作点**（`jj op restore`）：将本地仓库恢复到该操作结束时的状态，相当于回滚该点之后的操作。
- **撤销此操作**（`jj op revert`）：只反向应用所选操作，不整体回滚后续操作；可能产生冲突。

两项操作都需要确认，不会撤销远端服务器上的变更。JJ 控制台只记录关键操作，以及简短的结果或错误；查询和预演不记入日志。常用变更操作优先使用 Change ID。控制台里的 Change ID 使用 JJ 计算的最短唯一前缀；需要精确指定某个版本时（例如分歧变更），命令仍使用 Commit ID，控制台会在可解析时同时标出对应的 Change ID。

## 常用快捷键

| 快捷键 | 功能 |
|---|---|
| `Alt+1` / `Alt+2` / `Alt+3` / `Alt+4` | 切换日志图 / 工作副本 / 对比 / 操作历史视图 |
| `Ctrl+K` | 切换到工作副本视图 |
| `Ctrl+N` | 基于当前选中提交新建变更 (`jj new`) |
| `Ctrl+M` | 图谱选中两个提交后，打开创建合并提交对话框 |
| `Ctrl+D` | 对比已选中的两条记录或对比基准 |
| `Ctrl+T` | 抓取全部远端更新 (`jj git fetch --all-remotes`) |
| `Ctrl+Shift+K` | 打开推送对话框 (`jj git push`) |
| `Ctrl+Z` | 撤销上一步操作 (`jj undo`) |
| `Ctrl+Y` / `Ctrl+Shift+Z` | 重做操作 (`jj redo`) |
| `F5` | 刷新当前仓库状态 |

---

## 数据存储

- **便携式本地数据**：配置、缓存与日志保存在可执行文件同级的 `data/` 目录下（使用 `go run` 时位于当前工作目录的 `data/`）：
  - `data/config.json`：应用偏好与已打开项目状态。

---

## 目录结构

```text
.
├── main.go                 # 程序入口与窗口初始化
├── Makefile                # 构建、测试与静态检查脚本
├── mygo.json               # MyGo 应用打包配置
├── docs/                   # 设计与实现文档
├── internal/
│   ├── config/             # 便携路径与配置持久化
│   ├── i18n/               # 中/英文本地化词条
│   ├── jj/                 # jj CLI 封装、命令日志与提交图构建
│   ├── preview/            # 文件类型检测与结构化/图片预览
│   ├── theme/              # 主题预设与颜色映射
│   ├── uiapp/              # MyGo + Onevra 界面视图、对话框与交互逻辑
│   └── workspace/          # 多项目状态管理与 op_heads 文件监听
└── test-repos/             # 本地手工验证用示例仓库（已加入 .gitignore）
```
