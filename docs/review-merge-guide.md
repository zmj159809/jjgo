# 评审实现与跨分支合并指南

本文以当前工作副本的实现为准，用于把评审功能移植到其他分支，或解决合并时的冲突。它不是改造计划。[旧评估](review-feature-assessment.md) 中的「本地 JSON 为主、Git 可选」是历史方案，不应在合并时恢复。本文不要求连带采用窗口、主题、字体等无关改动。

## 1. 合并后必须保留的行为

| 场景 | 当前行为 |
| --- | --- |
| 标记已确认／待处理／未评审、写备注、勾选文件 | 先写仓库的 `refs/jjgo/review`，成功后才更新界面。失败时显示错误，不显示成功，也不让「全部确认并继续」执行后续操作。 |
| 移动或替换 jjgo | 已存入 Git 的评审不依赖 exe 或 `data/` 的位置；重新打开同一个仓库即可读取。应用偏好和最近项目仍独立保存在应用目录。 |
| 升级旧版 | 支持导入当前应用数据目录中、与该仓库路径匹配的旧 JSON。成功后改名为 `.json.migrated` 留档，导入失败保留原文件。不再为新安装创建本地评审目录。 |
| 常规 GUI 推送 | 默认勾选「同时推送评审记录」，仅可对本次取消。先推所选代码范围，成功后再向**同一个具名远端**推评审；评审失败不回滚代码，单独报告部分成功。 |
| 点击「推送评审记录」 | 只拉取、合并并推送评审引用，不推任何代码分支。优先 `origin`，否则用列表中的第一个远端。 |
| 命令行 `jj git push` | 不会自动推送评审引用。GUI 的组合推送不改变 Jujutsu 的代码推送范围。 |

## 2. 数据、读写与远端约定

- **身份与格式**：仓库内使用独立引用 `refs/jjgo/review`，tree 路径为 `<reviewerKey>/<ChangeID>.json`。沿用 [Record](../internal/review/types.go#L29) 的 JSON 字段和 [Git 后端](../internal/review/gitref.go) 的 `reviewerKey` 生成规则，否则会把历史记录误当成新记录。同一个 Change ID 出现在不同分支上仍是同一个评审对象；不同评审人的记录在 Git 中独立保留。当前界面的内存视图按 Change ID 取更新时间最新的一条（见 [Store.MergeRecords](../internal/review/store.go#L44)），不要误写成每位评审人各有一张卡片。
- **过期判断**：已确认记录优先比较内容指纹；只有记录或当前 revision 缺少指纹时才回退到 `ReviewedCommitID`。不要仅因 Commit ID 变化就判定过期，否则纯描述修改和内容不变的 rebase 也会使确认失效。JJ 日志模板通过 `hash(stringify(self.diff().git()))` 提供 `content_fingerprint`，需要同时保留 [模板](../internal/jj/client.go#L21) 和 [Revision 字段](../internal/jj/types.go#L75)。`root`、JJ 的 `mine()` 和配置的本人邮箱别名都不视为他人变更。
- **本地写入**：[EditGitRecords](../internal/review/git_store.go#L53) 从 Git 读快照，在临时内存 `Store` 上计算改动，只写入变更记录，再读回 Git 的实际结果。评审状态、备注、文件勾选和批量确认统一经 `saveReview`；不要恢复「先改内存或写 JSON，后台尽力写 Git」的旧路径。使用 `Client.GitRoot` 定位实际 Git 目录，不能拼接 `<repo>/.git`，否则非 colocated JJ 仓库会失败。
- **旧数据迁移**：[MigrateLegacyStore](../internal/review/git_store.go#L12) 用 `StorePath(reviewsDir, repoPath)` 计算旧文件名。迁移与正常写入都不能让同一评审人、同一 Change ID 的旧记录覆盖更新记录；时间相同保留已有 Git 记录，未变化不推进引用。打不开、解析失败或写引用失败时保留原数据并提示。旧应用若搬走且没带上旧 `data/`，仅存于旧 JSON 的评审不会被自动发现；应先用新版在原数据目录打开原仓库完成迁移。迁移不需要连接远端。
- **远端合并**：[SyncRemote](../internal/review/gitref.go#L126) 先拉到本次调用独有的临时引用，不写 `FETCH_HEAD`；按评审人和 Change ID 合并，比较 `UpdatedAt`，同时间优先本地。更新本地引用用 CAS，有分叉时合并提交保留双方历史；推送不强制。若最后推送被拒绝，返回已可在本地读取的记录以及错误。并发远端更新或远端拒绝自定义引用仍可能使推送失败，不应吞掉错误或改为强推。
- **仓库迁移与重新克隆不同**：移动 exe／打开同一 Git 仓库可直接读本地引用。新克隆不一定会自动获取这个非分支引用；需先在旧仓库推送评审，再在新仓库通过「推送评审记录」拉取并合并。未推送的评审只有原仓库或其完整备份保有。

## 3. 哪些改动要一起合并

| 合并单元 | 文件与入口 | 冲突时保留什么 |
| --- | --- | --- |
| 持久化与迁移 | [git_store.go](../internal/review/git_store.go)、[gitref.go](../internal/review/gitref.go)、[store.go](../internal/review/store.go)、[GitRoot](../internal/jj/client_m2.go#L588) | 优先采用 Git 持久化、迁移和远端合并的当前逻辑。保留 `Store` 读取旧 JSON 的能力及 `Records()` 防御性复制；运行时使用 `EmptyStore` 作内存快照，不再启用 JSON 后端。 |
| 项目初始化与 UI 状态 | [activateRepo](../internal/uiapp/app.go#L390)、[review_ops.go](../internal/uiapp/review_ops.go)、[project_state.go](../internal/uiapp/project_state.go) | 保留目标分支已有的项目页布局；打开项目后异步初始化 Git 评审。保留 `ReviewBusy`、`ReviewStoreErr`、`setReviewRecords` 和 UI 线程回调；成功后使文件勾选缓存失效，不覆盖还没保存的备注。 |
| 评审编辑入口 | [review_panel.go](../internal/uiapp/review_panel.go)、[log_view.go](../internal/uiapp/log_view.go)、[dialogs_m3.go](../internal/uiapp/dialogs_m3.go) | 按钮、备注、文件勾选、批量确认都接到 `saveReview`。成功后才继续被守卫拦住的操作；失败不得拿未落盘的状态放行。 |
| 推送集成 | [dialogs_m2.go](../internal/uiapp/dialogs_m2.go#L607)、[review_ops.go](../internal/uiapp/review_ops.go#L91)、[console.go](../internal/uiapp/console.go) | 保留目标分支的代码范围选择；评审复选框默认开启。勾选时「JJ 默认远端」空值不得提交，避免代码按配置推到一个远端、评审却推到 `origin`。保留手动推送按钮与进度、失败反馈。 |
| 配置与文案 | [config.go](../internal/config/config.go)、[preferences.go](../internal/uiapp/preferences.go)、[en.go](../internal/i18n/en.go)、[zh_hans.go](../internal/i18n/zh_hans.go)、[README](../README.md#L104) | 不恢复 `review_git_ref_enabled` / `review_git_ref_auto_push` 或对应开关；保留评审守卫、本人邮箱别名、远端超时。保留迁移所需路径计算，但不要在启动时创建旧评审目录。布局不同时按文案键和行为移植，不必整文件覆盖。 |
| 守卫与过期判定 | [guard.go](../internal/review/guard.go)、[types.go](../internal/review/types.go)、[dialogs_m3.go](../internal/uiapp/dialogs_m3.go#L141)、[JJ 日志模板](../internal/jj/client.go#L21) | 合并检查按当前操作快照查询 `(::source ~ ::target) & ~mine()`，不是只看 source 尖端，也不扫目标独有或无关分支。保留 Rebase／Squash 的独立影响范围及「忽略并继续」显式绕过。候选读取上限为 500，多取一条用于检测截断；这是客户端提醒，不是服务器强制规则。 |

**建议合并顺序**：先合并 JJ 日志模板、数据模型和后端，再接项目初始化与所有评审写入口，最后合并推送界面、配置和文案；测试随对应单元一起合并。不要只合并按钮改名或默认勾选，而漏掉 Git 写入和迁移。若目标分支对这些文件有交叉改动，优先保留行为不变量，避免直接以整个文件覆盖其独立改动。

合并后可以搜索 `ReviewGitRefEnabled`、`ReviewGitRefAutoPush`、`execSyncReviews` 和 `loadLocalGitRefReviews`，检查是否误保留旧开关或旧同步入口；再追踪生产代码中的 `LoadStore`，确认只用于旧数据迁移。

## 4. 验收清单

在临时仓库和临时裸远端验证，不要为验收向真实远端推送。PowerShell：

```powershell
$env:CGO_ENABLED = '0'
go test ./internal/review ./internal/uiapp -count=1
go test ./... -count=1
go tool mygo vet .
```

- [迁移测试](../internal/review/git_store_test.go#L14)：较旧的 JSON 不覆盖 Git 里的较新记录；成功后留档；引用加锁时编辑失败且没有假成功。
- [Git 后端测试](../internal/review/gitref_test.go)：colocated／非 colocated、相同记录不推进引用、非法 Change ID 不发布半批、远端推送被拒时保留本地结果、多克隆合并及不影响 `FETCH_HEAD`。
- [GUI 集成测试](../internal/uiapp/m3_test.go#L389)：迁移失败保留旧文件；手动推送成功后旧文件归档；代码推送默认包含评审；换新的应用数据目录打开同一仓库仍能读到评审。
- [评审与守卫测试](../internal/review/review_test.go)：内容不变的重写保持确认；内容变化标过期；共享祖先和目标独有提交不阻塞；即使 source 尖端是本人提交，也检查 source 链上的他人提交。
- 手动核对：单独「推送评审记录」不改 `refs/heads/*`；代码推送失败不继续推评审；仅评审推送失败时状态栏明确提示代码已推；选择空的「JJ 默认远端」时必须先取消同时推送评审，或改选具名远端。
