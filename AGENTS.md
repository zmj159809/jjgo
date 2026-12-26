# jjgo 仓库级 Agent 规范

本仓库的架构事实来源为根目录 [ARCHITECTURE.md](ARCHITECTURE.md)。开始跨模块改动前，先阅读该文档以确认分层方向与安全边界。

## 系统架构同步规则（强制）

每次修改涉及系统架构时，**必须在同一任务与同一提交内同步更新 `ARCHITECTURE.md`**，不得延后补写或留给后续提交。

### 何时必须更新 `ARCHITECTURE.md`

只要变更触及以下任一边界，即视为架构变更并触发同步更新：

1. **目录与入口变化。** 新增、删除、重命名或拆分顶层目录、`internal/*` 子包、可执行入口（包括 `main.go` 特殊启动标志与 `scripts/*` 工具）。
2. **包级依赖变化。** 非测试代码的 `import "jjgo/..."` 关系发生增删、跨层调整或新建协调包。
3. **核心运行链路变化。** 修改 `--at-op` 原子快照读取、`op_heads` 文件监听、`ProjectUIState` 读写与守卫并发隔离模型、后台任务到 UI 线程的代次校验机制，或局部差异编辑器自调用协议（`--jjgo-partial-editor`）。
4. **外部边界与存储变化。** 修改 `jj` 或 `git` 子进程执行器与进程树清理策略、CLI 参数与 fileset 转义规则、工作区 `os.Root` 文件沙箱、`refs/jjgo/review` 存储结构、配置与缓存路径解析策略或构建标签（如 `mygo_nowebview`）。

### 何时不要更新 `ARCHITECTURE.md`

仅在单个包内部修复缺陷、调整 UI 样式或文案、补充常规子命令封装或新增测试，且未改变目录布局、包依赖图、核心运行链路与架构不变量时，不要向 `ARCHITECTURE.md` 添加琐碎实现细节。

### 更新准确性要求（严禁猜测或凭记忆编造）

编辑 `ARCHITECTURE.md` 必须遵守以下核对步骤：

1. **从源码现查，不凭记忆写。** 修改前运行以下命令（或扫描非测试文件的 `"jjgo/` 导入）核实真实目录与包依赖，确保目录树、Mermaid 依赖图和职责表与工作区源码完全一致：
   ```powershell
   go list -e -buildvcs=false -tags mygo_nowebview -f '{{.ImportPath}} -> {{join .Imports ", "}}' . ./internal/... ./resources ./scripts/release
   ```
2. **标识符逐字匹配。** 文档中出现的目录路径、包名、类型名、函数名、CLI 标志、Git 引用名、配置字段和构建标签必须与当前源码定义一致，不得使用模糊代称或已删除的名称。
3. **只记录当前生效的真实架构。** 同步删除已被替代或移除的旧模块与旧流程。不要写入未实现的路线图设想、历史变更流水账或抽象空话。
4. **交付前交叉复核。** 完成架构改动后，对照当前变更（`jj diff` 或 `git diff`）逐项核查 `ARCHITECTURE.md`，确认新增边界均已覆盖且无过期描述残留。

## 仓库开发约束

- 本仓库存在 `.jj` 目录，版本控制操作优先使用 `jj` 命令。
- `dev-docs/` 被 `.gitignore` 忽略，属于本地工作笔记，不得在 `README.md`、`ARCHITECTURE.md` 或对外文档中作为公开链接目标。
- 修改 Go 代码后，优先执行 `go tool mygo vet .`、针对性 `go test -short ./...` 与 `go build -tags mygo_nowebview .` 验证编译与 MyGo UI 生命周期安全。
