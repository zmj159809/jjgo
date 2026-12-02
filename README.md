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
  - 书签创建、移动、推进、重命名、跟踪/取消跟踪、删除与遗忘，以及右上角快速书签切换器。
  - Push 对话框内置 `jj git push --dry-run` 实时预览；非交互式远端超时与凭据提示。
  - 完整 `jj op log` / `op show` 操作历史视图，支持 `undo`、`redo` 与 `jj op restore` 时间旅行恢复。
- **多项目标签页与外部变更监听**
  - 同时打开多个仓库标签页并各自保留视图/布局状态，自动监听 `.jj/repo/op_heads` 在外部终端执行 `jj` 后增量刷新。
  - 打开仅含 `.git` 的纯 Git 仓库（包括嵌套在 JJ 仓库内的纯 Git 目录）时自动引导 `jj git init --colocate`。
- **任意版本对比与文件渲染预览**
  - 支持任意两次提交/书签/Revset 对比，提供 Split / Unified Diff 以及 Markdown、结构化文本、SVG、位图的渲染与并排预览。
- **非本人修改评审与合并拦截**
  - 自动区分本人与他人的变更，支持 **未评审 / 待定 / 已确认** 状态、逐文件已阅勾选、多行备注及 Markdown 报告导出。
  - 以 `jj diff` 内容指纹判定 **需重审（stale）**：纯 rebase、仅修改描述等不改变内容的改写不会误报，只有实际内容变化才要求重新评审；旧记录自动回退到 CommitID 比较。
  - **MergeGuard** 在 Merge 对话框、多选合并以及 Rebase/Squash 前检查待合入范围内的未确认/过期变更，按整条合入链（`target..source`）检查并支持批量确认或显式忽略；候选过多时会提示截断。
  - 评审记录默认保存在本地便携目录；损坏的评审库会在评审面板显示提示并回退到内存存储，不会静默禁用功能。也可在设置中按需开启 **`refs/jjgo/review` 隐藏 Git Ref 同步**（按评审人分文件存储，不污染工作区与分支列表；读取时对超大记录有上限保护）。
- **主题、双语与命令控制台**
  - 内置 Follow System、JetBrains Dark、Catppuccin Mocha、Tokyo Night、Nord 等主题与中/英文即时切换。
  - 底部可折叠 JJ 命令控制台实时记录每条命令的耗时、退出码与输出。

---

## 环境要求

- **Go**：`1.27+`（参见 [go.mod](go.mod)）
- **Jujutsu (`jj`)**：`0.47+`（需在 `PATH` 中或在设置里指定路径）
- **Git**：用于远端操作、纯 Git 仓库检测及可选的 `refs/jjgo/review` 同步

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
make test-core   # config / i18n / theme / preview / review / workspace
make test-jj     # jj CLI 集成测试
make test-ui     # 无头 UI 回归测试

# MyGo 静态检查 + 测试 + 构建
make check
```

---

## 常用快捷键

| 快捷键 | 功能 |
|---|---|
| `Alt+1` / `Alt+2` / `Alt+3` / `Alt+4` | 切换日志图 / 工作副本 / 对比 / 操作历史视图 |
| `Ctrl+K` | 切换到工作副本视图 |
| `Ctrl+N` | 基于当前选中提交新建变更 (`jj new`) |
| `Ctrl+M` | 打开合并对话框 |
| `Ctrl+D` | 对比已选中的两条记录或对比基准 |
| `Ctrl+T` | 抓取全部远端更新 (`jj git fetch --all-remotes`) |
| `Ctrl+Shift+K` | 打开推送对话框 (`jj git push`) |
| `Ctrl+Z` | 撤销上一步操作 (`jj undo`) |
| `Ctrl+Y` / `Ctrl+Shift+Z` | 重做操作 (`jj redo`) |
| `F5` | 刷新当前仓库状态 |

---

## 数据与评审存储

- **便携式本地数据**：配置、缓存、日志与本地评审记录保存在可执行文件同级的 `data/` 目录下（使用 `go run` 时位于当前工作目录的 `data/`）：
  - `data/config.json`：应用偏好与已打开项目状态。
  - `data/reviews/<repo_hash>.json`：按仓库路径哈希隔离的本地评审记录。
- **可选的仓库内评审同步（默认关闭）**：在「设置」中开启 `refs/jjgo/review` 后，评审修改会同步写入仓库的隐藏 Git 引用 `refs/jjgo/review`（按评审人与 ChangeID 存储，不影响工作区与分支），可在评审筛选栏点击「同步评审」或在 Push 对话框勾选同步到远端。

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
│   ├── review/             # 本地评审存储、MergeGuard 与 refs/jjgo/review 后端
│   ├── theme/              # 主题预设与颜色映射
│   ├── uiapp/              # MyGo + Onevra 界面视图、对话框与交互逻辑
│   └── workspace/          # 多项目状态管理与 op_heads 文件监听
└── test-repos/             # 本地手工验证用示例仓库（已加入 .gitignore）
```
