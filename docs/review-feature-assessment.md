# 评审功能方案评估

- 评估对象：dev 书签 `6b2d7428 feat(review): 保留完整代码评审与 Git Ref 同步功能`
- 评估范围：`internal/review`、`internal/uiapp` 中的评审/守卫/同步集成
- 评估日期：2026-12-02

## 总体结论

**方案方向合理，但当前实现不建议直接合回 main。**

核心架构站得住：以 `ChangeID` 为主键、`CommitID` 做快照、本地 JSON 存储、可选 `refs/jjgo/review` 隐藏引用同步，符合 jj 的工作方式。但有两处会直接破坏核心承诺的实现缺陷，以及一处同步归属问题，需要先修。

## 值得肯定

- **主键选得对**：`ChangeID` 在 rebase/amend 后稳定，适合作为评审记录主键；`CommitID` 快照用于感知内容变化。
- **本地优先、仓库零污染**：评审数据放在应用数据目录，隐藏 ref 同步默认关闭，作为团队协作的可选项很克制。
- **同步格式设计巧妙**：按 `<reviewer>/<changeID>.json` 分文件存 tree，避免多人同时写一个 blob 的冲突；`update-ref` 使用 CAS、合并时建双父提交，工程实现干净。
- **测试质量高于平均**：有真实 jj 仓库、多 clone 同步，以及“不污染 working copy / branches / bookmarks”的断言。
- **拦截是可绕过的提醒而非硬锁**：合并守卫提供“忽略并继续”是合理的产品取舍，客户端本来也无法强约束。

## 必须修的问题

### P0：MergeGuard 的 revset 只检查 source 尖端，会大面积漏检

位置：`internal/review/guard.go:21`

```go
revset = fmt.Sprintf("((%s) ~ ::(%s)) & ~mine()", sourceRev, targetRev)
```

jj 的 `~` 是**纯集合差**（`x..y` 才等于 `::y ~ ::x`），裸 `source` 只代表那一个提交，不是它的祖先集。因此守卫实际只检查 source 的**最后一个提交**：

- 待合入分支上有 3 个他人提交，只检查第 3 个；
- 更糟的是，如果 source 尖端恰好是本人提交，`& ~mine()` 直接变成空集，分支里所有他人未评审提交全部放行。

语义验证：在当前仓库中 `main ~ ::dev` 得到 1 个提交，而 `::main ~ ::dev` 得到 2 个。

**修复**：

- 改为 `(::%s ~ ::%s) & ~mine()`（等价于 `target..source`）；
- `targetRev` 为空时也应使用 `::source & ~mine()`；
- 补一个“source 含多个提交、且尖端是本人”的测试。现有测试的 `feat/alice` 只有 1 个提交，正好掩盖了这个问题。

### P1：Stale 用 CommitID 判定，在 jj 中会频繁误报

位置：`internal/review/types.go:79` 的 `Evaluate`，只比较 `ReviewedCommitID != rev.CommitID`。

jj 的 CommitID 包含父提交、描述、作者等信息，因此：

- rebase 到新父提交（内容完全没变）→ CommitID 变 → 已确认变“需重审”；
- 只改描述 → 同样触发；
- 日常 `jj rebase` / 整理栈是高频操作，结果是评审状态频繁“过期”，用户会逐渐无视该警告，Guard 也失去意义。

**建议**：在 `Record` 中增加内容指纹字段，例如对 `jj diff --from <commit>- --to <commit>` 的 patch 做 hash，用它判断 stale；`CommitID` 只用于跳转和展示。旧记录该字段为空时回退到现有 CommitID 比较即可平滑迁移。

### P1：同步后评审人归属会错乱

位置：`internal/review/store.go:151`（`SetNote`）、`:178`（`SetFileReviewed`）不会更新 `Reviewer`；只有 `SetStatus` 会。

结合 `MergeRecords`（`:44`）“按 ChangeID 收敛、最新 `UpdatedAt` 胜”的行为，会出现：

1. 同步拉到 Bob 较新的记录，本地 Store 里的记录变成 `Reviewer=Bob`；
2. Alice 在本机改备注/勾文件，记录仍带 `Reviewer=Bob`；
3. `UpsertRecords` 据此写到 `reviewerKey(bob)/<change>.json`，覆盖 Bob 的记录，并把 Alice 的编辑记到 Bob 名下。

另外 `UpdatedAt` 使用本机时钟，多机时钟偏差也会让“最新胜”选错。

**建议二选一**：

- 推荐：本地 Store 改以 `(Reviewer, ChangeID)` 为主键，UI 聚合展示（本人状态优先 / 他人最新作参考），与 ref 的 per-reviewer 布局一致；
- 或：所有本地写操作都强制传入当前评审人并覆盖 `Reviewer`，远端记录只读合并、不参与本地路径覆盖。

### P1/P2：守卫入口覆盖与文档不符

位置：`internal/uiapp/dialogs_m3.go:183` 的 `guardNonSelfRewrite` 只检查单个提交，实际调用点只有 rebase 和 squash 两个对话框。而：

- rebase 支持 `source` / `branch` 模式，会重写整条链，只查 `TargetCommitID` 会漏掉后代他人提交；
- squash 会改写 `IntoCommitID`，目标可能是他人提交，当前只检查 `FromCommitID`；
- 计划文档宣称覆盖拖拽合并/变基/压缩及多选入口，但代码中没有对应的拖拽守卫调用。

**修复**：要么补齐按 revset 取“受影响集合”的检查（rebase 用 `target::` 一类范围排除目标祖先，squash 同时检查 into），要么把文档降级为“当前仅覆盖 Merge / Rebase / Squash 对话框”。

## P2：健壮性与安全

- **损坏的评审库会静默关闭功能**：`internal/uiapp/app.go:401` 使用 `store, _ := review.LoadStore(...)` 吞掉错误；JSON 损坏时 `store` 为 nil，评审面板和 MergeGuard 一起消失，用户没有任何提示。
- **远端 blob 无大小上限**：`internal/review/gitref.go:333` 的 `cat-file --batch` 会把 ref 中每个 `.json` 完整读入内存；恶意或误推的超大 blob 可以直接打爆进程。建议单条 1 MiB、总量 N MiB 上限，超限跳过。
- **git 环境变量清洗不一致**：`internal/review/gitref.go:586` 的 `nonInteractiveGitEnv` 只处理 `GIT_TERMINAL_PROMPT` / `GIT_SSH_COMMAND`，没有像 `internal/github/clone.go` 那样剔除 `GIT_CONFIG_*`、`GIT_TRACE*`、`GIT_CURL_VERBOSE`。建议复用同一套清洗逻辑。
- **合并候选上限 500 条**：`internal/review/guard.go:25` 静默截断，超大分支可能漏掉阻断项；至少要提示截断。
- **文件已阅勾选缓存不会随同步刷新**：`internal/uiapp/project_state.go:289` 的 `reviewCheckPtrs` 一旦创建就常驻，同步合并远端记录后已渲染的复选框不会更新，通常要重启或重新选择才正确。
- **孤儿记录**：change 被 absorb / squash / 丢弃后 ChangeID 消失，记录永久残留。可接受，但建议至少在导出/存储层有清理策略。

## 建议的收口顺序

1. 修 `guard.go:21` 的 revset + 多提交/尖端本人测试（P0，改动最小、收益最大）。
2. 确定 stale 语义：增加 diff 指纹字段（P1，影响使用体验和方案可信度）。
3. 修 reviewer 归属（P1，决定这套同步是“个人评审”还是“团队状态”，需先定产品语义）。
4. 补齐或降级守卫入口文档，处理 Store 加载失败提示、blob 上限、环境变量清洗（P2）。

方案本身不需要推倒重来；把 P0 和 stale 语义处理掉之后，这套“本地评审 + 可选 ref 同步 + 合并前提醒”的设计是成立且贴合 jj 工作流的。

## 修复验收清单

- [x] MergeGuard 对多提交 source 能完整拦截；source 尖端为本人时仍能拦截其中的他人提交。
  - revset 改为 `(::source ~ ::target) & ~mine()`；新增 `TestMergeGuardMultiCommitSourceWithSelfTip`（两个 Alice 提交 + 本人尖端，断言拦截 2 条）。
- [x] 纯 rebase / 仅改描述的已确认变更不再变为 stale；实际内容变化仍会变为 stale。
  - `Record.ContentFingerprint` 取 `hash(stringify(self.diff().git()))`，`Evaluate` 优先比较指纹，旧记录回退 CommitID；SetNote/SetFileReviewed 不再隐式刷新已确认记录的指纹。新增单测与真实 jj 集成测试，UI 测试覆盖“改描述不 stale / 改内容 stale”。
- [x] 多评审人同步后，备注/文件勾选不会写入他人的 reviewer 路径，也不会互相覆盖。
  - 采用评估中的方案二：`SetNote` / `SetFileReviewed` 强制传入当前评审人并覆盖 `Reviewer`，本地写入只更新自己的 `<reviewer>/<changeID>.json`；多 clone 测试验证 Bob 的记录不会被 Alice 的本地编辑覆盖。
- [x] 评审库损坏时 UI 有明确错误提示，而不是静默禁用评审功能。
  - 加载失败时回退到内存 Store 并在评审面板显示 `review.store_error` 警告（不写回损坏文件）。
- [x] 从远端 ref 读取记录时有大小上限，超大/非法记录被跳过而不影响其他记录。
  - `ls-tree -l` 先按单条 1 MiB / 总量 100 MiB 过滤，`cat-file --batch` 解析层再做一次上限保护；被跳过的记录不影响其余记录。
- [x] rebase `source`/`branch`、squash `into` 的守卫行为与文档描述一致。
  - `-r`/`-s` 使用 `(<target>)::`；`-b` 使用 `((<target>) ~ ::(<dest>))::`；squash 同时检查 `from` 与 `into`（未指定 into 时取父提交）。守卫候选截断时会提示；文档已同步为“未覆盖 DAG 拖拽与 Bookmark 推进”。

## 修复记录

修复提交：`478783a3cff16682bf2a4bc38524ebc2fb80f4e4`（`fix(review): 修复合并守卫漏检、Stale 误报与同步归属`），已合入 `dev` 书签。

- 合并守卫：修正 revset、补充多提交/尖端本人测试、候选上限截断提示、rebase/squash 受影响集合、异步查询期间显示 Loading。
- Stale 语义：jj 日志模板新增 `content_fingerprint`，记录与 UI 判定改为内容优先；仅改描述或内容等价的 rebase 保持已确认。
- 评审人归属：所有本地写路径统一带上当前评审人；同步拉取的远端记录不触发回写。
- 健壮性：损坏 Store 的可见提示、远端 blob 大小上限（预过滤 + 解析层兜底）、git 环境变量清洗（`GIT_CONFIG_*` / `GIT_TRACE*` / `GIT_CURL_VERBOSE`）、同步后失效文件已阅复选框缓存。
- 验证：`go test ./...` 全量通过。

## 结论

P0、P1 与主要 P2 已处理，修复后该评审功能可以合回 main。剩余可后续跟进项：DAG 拖拽/推进 Bookmark 入口接入守卫、孤儿记录清理策略、多机时钟偏差下的 `UpdatedAt` 收敛。
