package i18n

func init() {
	for _, m := range [][3]string{
		{"ops.abandon_btn", "Delete Operation (jj op abandon)", "删除此操作 (jj op abandon)"},
		{"ops.abandon_before_btn", "Delete Operation & Older History (jj op abandon ..)", "删除此操作及之前历史 (jj op abandon ..)"},
		{"ops.abandon_all_btn", "Clear All Logs", "清理全部"},
		{"ops.abandon_title", "Delete operation log entry?", "删除操作日志？"},
		{"ops.abandon_msg", "Remove only the selected operation from the operation log while keeping older history.", "仅从操作日志中移除所选的这一条记录，更早的历史操作会保留。"},
		{"ops.abandon_before_title", "Delete operation and older history?", "删除此操作及之前历史？"},
		{"ops.abandon_before_msg", "Remove the selected operation and all older history while keeping the root and newer operations.", "移除所选操作及其之前的全部历史记录（保留根操作与后续操作）。"},
		{"ops.abandon_before_affected", "%s (and all older history) — %s", "%s（含此前全部历史）— %s"},
		{"ops.abandon_all_title", "Clear all operation logs?", "清理全部操作日志？"},
		{"ops.abandon_all_msg", "Remove all historical operations while keeping only the current operation and the root operation.", "保留当前操作与根操作，移除两者之间的全部历史操作记录。"},
		{"ops.abandon_all_affected", "All historical operations except current and root", "除当前操作与根操作外的全部历史操作"},
		{"ops.abandon.warning", "Abandoned records are removed from the operation log and cannot be restored with Undo; descendant operations are reparented with new operation IDs. Without GC, only the latest deletion can be rolled back from this page before leaving or making any new operation; otherwise it cannot be recovered.", "被删除的记录将从操作日志中移除，无法通过 Undo 撤回；后续操作会重新挂接且操作 ID 会发生变化。未勾选 GC 时，在离开此页面且未产生新操作前，可通过页内「回溯」恢复最近一次删除；否则无法恢复。"},
		{"ops.abandon.gc_option", "Also run jj util gc --expire=now to reclaim disk space immediately", "同时执行 jj util gc --expire=now 立即回收磁盘"},
		{"ops.abandon.gc_note", "GC permanently wipes all unreachable objects immediately (including commits abandoned within the last 2 weeks) and clears any in-page rollback backup. Old operation IDs will be completely unrecoverable and large repos may take longer.", "注意：GC 会立即物理抹除不可达旧对象（含最近 2 周内已废弃的普通提交），并清空页内回溯缓存；之后即使知道旧操作 ID 也完全无法恢复，且大仓库耗时可能较长。"},
		{"ops.abandon.backup_banner", "Cached latest deletion (%s, old HEAD %s). Roll back before leaving this page or making any new operation.", "已缓存最近一次删除前的历史（%s，旧 HEAD %s），离开此页面或产生新操作前可回溯。"},
		{"ops.abandon.backup_all_label", "Clear All Logs", "清理全部"},
		{"ops.abandon.rollback_btn", "Roll Back", "回溯"},
		{"ops.abandon.rollback_tip", "Uses jj op integrate to reattach the previous operation chain. Adds a merge entry in the operation log; working copy and commits are unchanged.", "通过 jj op integrate 接回旧操作链；日志中会生成一条合并记录，工作区与代码不受影响。"},
		{"ops.abandon.dismiss_btn", "Dismiss", "忽略"},
		{"ops.abandon.rolled_back", "Operation log rolled back", "已回溯至删除前的操作历史"},
		{"ops.abandon.rollback_stale", "Repository state changed after deletion; in-page rollback cache was cleared to avoid conflicts or a stale working copy.", "删除后仓库已产生新操作，已自动清除页内回溯缓存以避免工作区过期或视图冲突。"},
		{"ops.abandoned", "Operation log entry deleted", "已删除操作日志记录"},
		{"ops.abandoned_before", "Operation and older history deleted", "已删除所选操作及之前历史"},
		{"ops.abandoned_all", "All historical operation logs cleared", "已清理全部历史操作日志"},
		{"ops.abandoned_gc", "Operation log entry deleted and garbage collected", "已删除操作日志并完成垃圾回收"},
		{"ops.abandoned_before_gc", "Operation and older history deleted and garbage collected", "已删除所选操作及之前历史并完成垃圾回收"},
		{"ops.abandoned_all_gc", "Operation logs cleared and garbage collected", "已清理全部操作日志并完成垃圾回收"},
		{"ops.abandon_gc_err", "Operation log was abandoned, but garbage collection failed: %s", "操作日志已清理，但垃圾回收失败：%s"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
