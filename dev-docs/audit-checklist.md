# jjgo 隐患审计清单

用于跟踪 `jjgo` 全项目隐患审计结果，按严重级别分批修复并逐项验证。

基线检查时间（2026-12-06）：`go vet ./...`、`go tool mygo vet ./...`、`CGO_ENABLED=0 go test -count=1 ./...` 均通过；`go build -tags mygo_nowebview ./...` 因本地忽略目录 `test-repos/repo-second/service.go` 报错；本机缺少 `gcc` 未能执行 `-race`。

## P0 严重隐患

- [x] **P0-1 预览区“外部打开”存在任意可执行文件执行与符号链接逃逸**（已修复并验证）
  - 位置：[`internal/uiapp/preview_view.go`](../internal/uiapp/preview_view.go#L363-L395)、[`internal/uiapp/app.go`](../internal/uiapp/app.go#L58)、[`internal/uiapp/workspace_file_actions_ui.go`](../internal/uiapp/workspace_file_actions_ui.go#L102)、[`internal/uiapp/workspace_launch_windows.go`](../internal/uiapp/workspace_launch_windows.go#L14-L53)
  - 根因：直接拼接 `filepath.Join(p.Path, ...)` 并在 UI 线程同步调用 `mygo.Shell.OpenPath`，缺少 `os.OpenRoot` 沙箱与符号链接校验，且走默认 `"open"` 动词，点击不可信仓库中的 `.bat`/`.exe`/`.ps1`/`.lnk`/`.app` 会直接执行。
  - 修复结果：改为 `openPreviewFileExternal`，在后台线程通过 `workspaceActionPath` 做 `os.OpenRoot` 与符号链接、元数据、目录校验，通过统一 `execLaunchPath(..., false, true)` 以编辑模式打开，Windows 下对 `.lnk`/`.url` 直接改走 System32 的 `notepad.exe`，失败错误通过 `StatusErr` 与错误提示反馈。新增回归测试 [`internal/uiapp/preview_open_external_test.go`](../internal/uiapp/preview_open_external_test.go)。
- [x] **P0-2 `p.Loading` 兼作读刷新状态与写互斥锁，允许并发破坏性 JJ 写操作**（已修复并验证）
  - 位置：[`internal/uiapp/project_state.go`](../internal/uiapp/project_state.go#L166-L246)、[`internal/uiapp/app.go`](../internal/uiapp/app.go#L604-L970)、[`internal/uiapp/dialogs_m3.go`](../internal/uiapp/dialogs_m3.go#L210-L320)、[`internal/uiapp/review_ops.go`](../internal/uiapp/review_ops.go#L290-L325)、[`internal/uiapp/workspace_dialog.go`](../internal/uiapp/workspace_dialog.go#L265-L420)、[`internal/uiapp/conflict_state.go`](../internal/uiapp/conflict_state.go#L127-L230)
  - 根因：读刷新（`refreshProjectAtOp`、`RefreshProject`、`RefreshLogOnly`）和守卫查询（`runMergeWithGuard`、`guardNonSelfRewrite`）共用并直接清零 `p.Loading`，在多步写操作或慢写操作中途释放写互斥锁。
  - 修复结果：在 `ProjectUIState` 中拆分 `writing`、`refreshing`、`guardOps`，由 `beginWrite`/`beginConflictWrite`/`endWrite`/`beginRefresh`/`endRefresh`/`beginGuard`/`endGuard` 集中维护并派生 `p.Loading` 与 `p.BusyMsg`，读刷新与守卫任务均无法清零进行中的写锁。新增回归测试 [`internal/uiapp/write_lock_test.go`](../internal/uiapp/write_lock_test.go)。

## P1 高危隐患

- [x] **P1-1 生产环境 `plain.NewShell` 下全部 18 个全局快捷键在焦点移出内容区后失效**（已修复并验证）
  - 位置：[`internal/uiapp/app.go`](../internal/uiapp/app.go#L271)、[`internal/uiapp/app.go`](../internal/uiapp/app.go#L324-L417)、[`main.go`](../main.go#L83-L95)
  - 根因：`installShortcuts` 使用 `c.OnShortcut`，在 `plain.NewShell` 的 `"content"` 容器内被绑定到父容器焦点子树而非窗口级 `c.OnWindowShortcut`。
  - 修复结果：将 `installShortcuts` 全部 20 处全局快捷键注册替换为 `c.OnWindowShortcut`，并新增嵌套 Shell 布局回归测试 [`internal/uiapp/shortcuts_shell_test.go`](../internal/uiapp/shortcuts_shell_test.go) 覆盖无焦点、顶栏焦点与模态弹窗拦截。
- [x] **P1-2 `Config.RemoveOpenProject` 存在负下标切片访问 panic**（已修复并验证）
  - 位置：[`internal/config/config.go`](../internal/config/config.go#L287-L301)、[`internal/workspace/manager.go`](../internal/workspace/manager.go#L72-L84)
  - 根因：`idx == -1` 且 `c.ActiveProjectID == id`、列表非空时，执行 `c.OpenProjectIDs[-1]` 触发崩溃。
  - 修复结果：在 `Config.RemoveOpenProject` 与同类模式 `workspace.Manager.Close` 中补齐 `idx >= 0 && idx < len(...)` 边界条件，并在 [`internal/config/config_test.go`](../internal/config/config_test.go#L162-L179) 中新增防 panic 回归测试。
- [x] **P1-3 标签栏遍历 `a.projectOrder` 时原地修改切片导致跳项与重复 Key panic**（已修复并验证）
  - 位置：[`internal/uiapp/toolbar.go`](../internal/uiapp/toolbar.go#L124)、[`internal/uiapp/workspace_files_view.go`](../internal/uiapp/workspace_files_view.go#L19)
  - 根因：循环中直接调用 `closeProject` 原地改写 `a.projectOrder` 底层数组。
  - 修复结果：在标签栏和文件标签栏循环中改为遍历切片快照副本，并新增回归测试 [`internal/uiapp/p1_batch_d_test.go`](../internal/uiapp/p1_batch_d_test.go)。
- [x] **P1-4 未转义的文件路径被 Jujutsu 解析为 fileset 表达式（范围反转、常见路径报错、空路径全提交升级）**（已修复并验证）
  - 位置：[`internal/jj/client.go`](../internal/jj/client.go)、[`internal/jj/client_m2.go`](../internal/jj/client_m2.go)、[`internal/jj/client_m3.go`](../internal/jj/client_m3.go)、[`internal/jj/conflict.go`](../internal/jj/conflict.go)
  - 修复结果：统一通过 `filesetPath`（`root-file:"..."`）与 `normalizeFilesetPaths` 转义全部 fileset 位置参数，且在 `Restore`/`Squash`/`Absorb` 传入全空规范化路径时返回错误拒绝全提交升级；新增实机 JJ 回归测试 [`internal/jj/security_and_runner_test.go`](../internal/jj/security_and_runner_test.go)。
- [x] **P1-5 多处 JJ 位置参数缺少 `--` 分隔符导致 CLI 标志注入**（已修复并验证）
  - 位置：[`internal/jj/client.go`](../internal/jj/client.go)、[`internal/jj/client_m2.go`](../internal/jj/client_m2.go)、[`internal/jj/client_m3.go`](../internal/jj/client_m3.go)、[`internal/jj/workspaces.go`](../internal/jj/workspaces.go)、[`internal/jj/runner.go`](../internal/jj/runner.go)
  - 修复结果：在 `jj 0.48.0` 逐子命令验证后，将选项统一前移并在位置参数前补齐 `--` 分隔符，同步修正 `consoleCommitChanges` 解析与 [`internal/jj/security_and_runner_test.go`](../internal/jj/security_and_runner_test.go) 中 19 项前导 `-` 注入实测。
- [x] **P1-6 便携模式强制写 `<exe>/data` 破坏安装包持久化，Windows NSIS 卸载递归清空配置**（已修复并验证）
  - 位置：[`internal/config/config.go`](../internal/config/config.go)、[`main.go`](../main.go#L33-L45)
  - 修复结果：`ResolvePortablePaths`/`EnsurePortablePaths` 识别 macOS `.app`、Linux 系统安装目录、Windows `Program Files` 与带 `uninstall.exe` 的 NSIS 安装目录，并对便携目录执行可写探针，不可写或受管安装时自动回落到标准用户配置与缓存目录；新增测试 [`internal/config/config_test.go`](../internal/config/config_test.go)。
- [x] **P1-7 多评审人通过 `EditGitRecords` 编辑备注或文件勾选时发生跨评审人记录污染**（已修复并验证）
  - 位置：[`internal/review/store.go`](../internal/review/store.go)、[`internal/review/gitref.go`](../internal/review/gitref.go)
  - 修复结果：`Store` 内按评审人隔离保存 `byReviewer`，`SetStatus`/`SetNote`/`SetFileReviewed`/`BatchConfirm` 仅修改当前评审人自身记录后再派生合并视图，并对等时间戳引入确定性排序；新增测试 [`internal/review/git_store_test.go`](../internal/review/git_store_test.go)、[`internal/review/gitref_test.go`](../internal/review/gitref_test.go)。
- [x] **P1-8 Review Guard 超过 500 条截断、含 `|` revset 及空指纹记录可被静默绕过**（已修复并验证）
  - 位置：[`internal/review/types.go`](../internal/review/types.go)、[`internal/review/guard.go`](../internal/review/guard.go)
  - 修复结果：`HasBlocking()` 在 `Truncated == true` 时返回 `true`；`CheckMerge` 为 `::(%s)` 补齐括号；`Evaluate` 拒绝同时缺少指纹和 `ReviewedCommitID` 的已确认记录；新增测试 [`internal/review/review_test.go`](../internal/review/review_test.go)。
- [x] **P1-9 子进程缺少进程树清理与 `WaitDelay` 导致超时挂起与 `GitRefBackend.mu` 死锁；纯 JJ 环境 `git commit-tree` 缺身份失败；Windows 克隆 Job Object 竞态**（已修复并验证）
  - 位置：[`internal/jj/runner.go`](../internal/jj/runner.go)、[`internal/jj/exec_windows.go`](../internal/jj/exec_windows.go)、[`internal/jj/exec_other.go`](../internal/jj/exec_other.go)、[`internal/review/gitref.go`](../internal/review/gitref.go)、[`internal/review/git_exec_windows.go`](../internal/review/git_exec_windows.go)、[`internal/review/git_exec_unix.go`](../internal/review/git_exec_unix.go)、[`internal/github/process_windows.go`](../internal/github/process_windows.go)
  - 修复结果：统一为 `jj`/`git` 执行器配置 2s `WaitDelay`、Windows `CREATE_SUSPENDED` + Kill-On-Close Job Object 与 Unix 进程组强杀；`commitTreeLocked` 在缺少 Git 身份时自动以回退身份重试一次；Windows 克隆改为 `CREATE_SUSPENDED` 先绑 Job Object 再恢复线程；新增取消/无身份/快退回归测试。
- [x] **P1-10 工作区文件非原子原地覆盖（`WriteAt` + `Truncate`）与 UI 线程同步磁盘 I/O**（已修复并验证）
  - 位置：[`internal/uiapp/workspace_files.go`](../internal/uiapp/workspace_files.go)、[`internal/uiapp/workspace_editor.go`](../internal/uiapp/workspace_editor.go)、[`internal/uiapp/workspace_files_view.go`](../internal/uiapp/workspace_files_view.go)
  - 修复结果：`writeWorkspaceTextFile` 改为 `os.Root` 同目录临时文件写入、`Sync()`、重校验 `SameFile` 后 `r.Rename` 原子替换；文件打开、保存与放弃重读全部迁离 UI 线程并加忙碌保护；新增测试 [`internal/uiapp/p1_batch_d_test.go`](../internal/uiapp/p1_batch_d_test.go)。
- [x] **P1-11 冲突解决器后置校验失败锁死会话、`openConflictView` 误判 `@`、2 小时无取消外部合并锁死标签**（已修复并验证）
  - 位置：[`internal/uiapp/conflict_state.go`](../internal/uiapp/conflict_state.go)、[`internal/uiapp/conflict_view.go`](../internal/uiapp/conflict_view.go)
  - 修复结果：手动保存后置校验失败时同步更新 `s.head`、`s.rev.CommitID` 与 `s.doc.original` 以支持直接重试；打开工作副本 `@` 冲突时自动对齐新快照提交；外部合并支持可取消上下文与界面取消按钮；新增实机 JJ 回归测试 [`internal/uiapp/p1_batch_d_test.go`](../internal/uiapp/p1_batch_d_test.go)。
- [x] **P1-12 多项目生命周期竞态（已关标签继续执行写操作、全局弹窗回退错仓库、工作区删除忽略关标签失败、启动恢复乱序）**（已修复并验证）
  - 位置：[`internal/uiapp/project_state.go`](../internal/uiapp/project_state.go)、[`internal/uiapp/app.go`](../internal/uiapp/app.go)、[`internal/uiapp/dialogs.go`](../internal/uiapp/dialogs.go)、[`internal/uiapp/dialogs_m2.go`](../internal/uiapp/dialogs_m2.go)、[`internal/uiapp/dialogs_m3.go`](../internal/uiapp/dialogs_m3.go)、[`internal/uiapp/remotes_dialog.go`](../internal/uiapp/remotes_dialog.go)、[`internal/uiapp/tag_dialog.go`](../internal/uiapp/tag_dialog.go)、[`internal/uiapp/workspace_dialog.go`](../internal/uiapp/workspace_dialog.go)、[`internal/uiapp/log_drag.go`](../internal/uiapp/log_drag.go)、[`internal/uiapp/divergent.go`](../internal/uiapp/divergent.go)
  - 修复结果：新增每项目取消上下文与 `isProjectClosed` 统一回调守卫；关闭项目自动取消任务并关闭归属弹窗；所有弹窗改为 `dialogProject` 拒绝跨仓库回退；`closeOtherTabForWorkspaceRoot` 在目标标签未关闭时中止删除；`ReopenLastProjects` 按配置顺序与原激活标签无竞态恢复；新增测试 [`internal/uiapp/p1_batch_e_test.go`](../internal/uiapp/p1_batch_e_test.go)。
- [x] **P1-13 Push 弹窗 `DryRunGen` 重置与加载中可提交绕过远端删除确认**（已修复并验证）
  - 位置：[`internal/uiapp/app.go`](../internal/uiapp/app.go)、[`internal/uiapp/dialogs_m2.go`](../internal/uiapp/dialogs_m2.go#L648-L923)
  - 修复结果：改为 `App` 级单调递增 `pushDryRunSeq` 与前序 dry-run 取消句柄，并在 `DryRunLoading` 为真时禁用推送确认按钮；新增测试 [`internal/uiapp/p1_batch_e_test.go`](../internal/uiapp/p1_batch_e_test.go)。
- [x] **P1-14 拖放与工作副本操作漏检未保存草稿，且在命令执行前清空 `WCDescDirty`**（已修复并验证）
  - 位置：[`internal/uiapp/app.go`](../internal/uiapp/app.go)、[`internal/uiapp/log_drag.go`](../internal/uiapp/log_drag.go)
  - 修复结果：为拖放、Abandon、Restore 及全部改写工作副本的写操作补齐 `blockIfDirtyDraft` 守卫，并将 `p.WCDescDirty = false` 移至 `runWriteOpInternal` 成功回调内执行；新增测试 [`internal/uiapp/p1_batch_e_test.go`](../internal/uiapp/p1_batch_e_test.go)。
- [x] **P1-15 JSON 预览无界缩进 OOM 放大与 Compare 选择器每帧全量重建**（已修复并验证）
  - 位置：[`internal/preview/format.go`](../internal/preview/format.go)、[`internal/config/config.go`](../internal/config/config.go)、[`internal/jj/runner.go`](../internal/jj/runner.go)、[`internal/uiapp/compare_view.go`](../internal/uiapp/compare_view.go)
  - 修复结果：`FormatStructured` 改为有界 `cappedBuffer` 缩进流（超限回落原始文本），`config.applyDefaults` 补齐上限钳制，`ExecRunner` 补齐 `limitedBuffer` 有界 stdout/stderr 捕获，Compare 选择器限制 `all()` 拉取并按状态键缓存 `O(N)` 索引结果；新增测试 [`internal/preview/preview_test.go`](../internal/preview/preview_test.go)、[`internal/jj/security_and_runner_test.go`](../internal/jj/security_and_runner_test.go)、[`internal/uiapp/p1_batch_e_test.go`](../internal/uiapp/p1_batch_e_test.go)。

## P2 中危隐患

- [x] **P2-1 书签/标签缺少 `exact:` 转义 `{}` 及模式前缀，含 `@` 符号拼接错误**（[`internal/jj/client_m2.go`](../internal/jj/client_m2.go#L222-L434)）
- [x] **P2-2 `ReadJJConfig` + `SetJJConfig` 损坏数组型 `ui.diff-editor`/`ui.merge-editor` 且误用 `strconv.Quote`**（[`internal/jj/config_manage.go`](../internal/jj/config_manage.go#L56-L136)）
- [x] **P2-3 `SquashArgs` 在 `!UseDestMessage && Message == ""` 时触发交互式 `$EDITOR` 挂起**（[`internal/jj/client_m2.go`](../internal/jj/client_m2.go#L476-L480)）
- [x] **P2-4 `GitRefBackend.buildTreeLocked` 在树深度 >= 2 时失败，且 `loadRefRecordsLocked` 未校验 JSON 与路径绑定**（[`internal/review/gitref.go`](../internal/review/gitref.go#L183-L479)）
- [x] **P2-5 `GitRefBackend.SyncRemote` 缺少 CAS 重试且硬编码 40 零 SHA-1 破坏 SHA-256 仓库**（[`internal/review/gitref.go`](../internal/review/gitref.go#L221-L528)）
- [x] **P2-6 空指纹复确认保留旧 `ContentFingerprint` 致永久 `Stale`；文件型 `Store` 落盘失败无内存回滚**（[`internal/review/store.go`](../internal/review/store.go#L54-L274)）
- [x] **P2-7 非交互环境遗漏 `ASKPASS`/`GCM_INTERACTIVE`，错误输出未脱敏内嵌 URL 凭据**（[`internal/jj/runner.go`](../internal/jj/runner.go#L261-L547)、[`internal/review/gitref.go`](../internal/review/gitref.go#L552-L666)）
- [x] **P2-8 过期 `gh` token 或无法解密的旧 PAT 阻断 `optional=true` 公开 HTTPS 克隆**（[`internal/github/github.go`](../internal/github/github.go#L135-L147)）
- [x] **P2-9 `workspace.Manager`/`Project` 监听器开关竞态泄漏与高频外部 op 事件丢弃**（[`internal/workspace/manager.go`](../internal/workspace/manager.go#L30-L107)、[`internal/workspace/project.go`](../internal/workspace/project.go#L167-L268)）
- [x] **P2-10 损坏 `config.json` 静默重置覆写、缺少 `fsync`，以及大小写敏感系统项目 ID 碰撞**（[`main.go`](../main.go#L45-L52)、[`internal/config/config.go`](../internal/config/config.go#L178-L255)）
- [x] **P2-11 `preview.ResolveMarkdownAssetPath` 绕过（UNC 反斜杠、Windows 盘符、`file:`/`ftp:`）**（[`internal/preview/detector.go`](../internal/preview/detector.go#L64-L99)）
- [x] **P2-12 远端弹窗关闭按钮引用缺失的 i18n 键 `"dialog.close"`**（[`internal/uiapp/remotes_dialog.go`](../internal/uiapp/remotes_dialog.go#L343)）
- [x] **P2-13 7 个操作弹窗在 `p.Loading` 为真时未禁用确认按钮导致表单输入静默丢失**（[`internal/uiapp/dialogs.go`](../internal/uiapp/dialogs.go#L86-L136)、[`internal/uiapp/dialogs_m2.go`](../internal/uiapp/dialogs_m2.go#L206-L604)、[`internal/uiapp/dialogs_m3.go`](../internal/uiapp/dialogs_m3.go#L198-L435)）
- [x] **P2-14 启动指纹预热竞态及合并时机错位导致已变基确认评审误报 `Stale`**（[`internal/uiapp/app.go`](../internal/uiapp/app.go#L532-L664)、[`internal/uiapp/review_ops.go`](../internal/uiapp/review_ops.go#L48-L147)）
- [x] **P2-15 工作区新建弹窗 `SourceLabel` 陈旧、远端弹窗 `PendingSelect` 卡死、设置恢复系统语言失效**（[`internal/uiapp/workspace_dialog.go`](../internal/uiapp/workspace_dialog.go#L172-L233)、[`internal/uiapp/remotes_dialog.go`](../internal/uiapp/remotes_dialog.go#L105-L383)、[`internal/uiapp/settings_dialog.go`](../internal/uiapp/settings_dialog.go#L193-L299)）
- [x] **P2-16 拖放允许 `root()` 变基或合并、未保存弹窗报错不可见且外删文件卡死、Compare 交换或选择不同步、空解析残留旧 DiffState**（[`internal/uiapp/log_drag.go`](../internal/uiapp/log_drag.go#L63-L80)、[`internal/uiapp/workspace_editor.go`](../internal/uiapp/workspace_editor.go#L149-L198)、[`internal/uiapp/compare_view.go`](../internal/uiapp/compare_view.go#L25-L330)、[`internal/uiapp/app.go`](../internal/uiapp/app.go#L855-L907)）
- [x] **P2-17 评审筛选每帧重建 DAG、Diff 注解每帧重复全量测宽 3 到 4 次、文件树遇单个无权项整体失败且展开大目录**（[`internal/uiapp/log_view.go`](../internal/uiapp/log_view.go#L314-L405)、[`internal/uiapp/diff_annotations.go`](../internal/uiapp/diff_annotations.go#L318-L384)、[`internal/uiapp/workspace_files.go`](../internal/uiapp/workspace_files.go#L23-L74)）
- [x] **P2-18 Unix 外部编辑无法解析多词 `$VISUAL`/`$EDITOR` 且拉起无 TTY 终端编辑器**（[`internal/uiapp/workspace_launch_other.go`](../internal/uiapp/workspace_launch_other.go#L26-L41)）
- [x] **P2-19 发布脚本破坏 macOS `.app` 符号链接、缺 `makensis` 时静默漏打安装器、缺少 `outDir` 重叠保护**（[`scripts/release/main.go`](../scripts/release/main.go#L77-L288)）

## P3 低危隐患

- [x] **P3-1 `mygo.json` 仍使用占位符标识符 `com.example.jjgo`**（[`mygo.json`](../mygo.json#L3)）
- [x] **P3-2 `pages.yml` 使用可变 action 标签（内部规划与审计文档已移至 `dev-docs/`）**（[`.github/workflows/pages.yml`](../.github/workflows/pages.yml#L29-L41)）
- [x] **P3-3 `BuildGraph` 省略父提交纵线泄漏与 `buildFileTree` 顶层去重 O(R^2)**（[`internal/jj/graph.go`](../internal/jj/graph.go#L101-L175)、[`internal/uiapp/file_tree.go`](../internal/uiapp/file_tree.go#L30-L39)）
- [x] **P3-4 `FileShowBytes` 宽泛匹配 `"not found"` 吞掉缺失 `jj` 二进制且漏设 `templates.file_show=""`**（[`internal/jj/client_m3.go`](../internal/jj/client_m3.go#L98-L111)）
- [x] **P3-5 Settings About 每帧系统调用与“清除 PAT”持久化取消的实时预览**（[`internal/uiapp/settings_dialog.go`](../internal/uiapp/settings_dialog.go#L953-L1064)）
- [x] **P3-6 `Makefile` 未引用变量、`GOFLAGS` 空白切分与 `test-repos` 阻断本地 `go build ./...`**（[`Makefile`](../Makefile#L39-L77)、`test-repos/repo-second/service.go`）

## P2/P3 修复验收（2026-12-06）

- 全量 Go 测试、Go vet、MyGo vet、`mygo_nowebview` 构建和 Linux 交叉构建均通过。真实 JJ 与 Git 用例验证了字面名称、数组配置、评审引用和 SHA-256。
- 已生成 Windows 便携 ZIP 与 NSIS 安装器，并核对产物的 `SHA256SUMS`。归档回归覆盖 `.app` 符号链接与发布目录重叠。新应用标识已在 Windows 可执行文件资源中确认。
- 当前环境缺少 C 编译器，`-race` 未执行成功。桌面终端的实机启动和 Pages 生产部署未执行。
