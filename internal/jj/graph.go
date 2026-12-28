package jj

// NodeStyle 对 DAG 图形列中提交节点的渲染样式进行分类。
type NodeStyle uint8

const (
	NodeNormal NodeStyle = iota
	NodeWorkingCopy
	NodeEmpty
	NodeConflict
	NodeImmutable
	NodeRoot
)

// GraphLane 表示跨越一行的纵向直通泳道。
type GraphLane struct {
	Column   int
	ColorIdx int
}

// GraphEdge 将行上半部或下半部的泳道连接到目标泳道。
type GraphEdge struct {
	FromCol  int
	ToCol    int
	ColorIdx int
	IsMerge  bool
	Elided   bool
}

// GraphRow 保存单条修订行计算出的 DAG 几何信息。
type GraphRow struct {
	Column    int
	ColorIdx  int
	PassLanes []GraphLane
	InEdges   []GraphEdge
	OutEdges  []GraphEdge
	MaxCols   int
	Style     NodeStyle
}

type activeLane struct {
	commitID string
	colorIdx int
}

// BuildGraph 按日志顺序为修订分配确定性的 DAG 泳道与边。
func BuildGraph(revs []Revision) []GraphRow {
	if len(revs) == 0 {
		return nil
	}

	// 1. 记录当前可见集合，供出边判断是否在页边界被省略。
	present := make(map[string]bool, len(revs))
	for _, r := range revs {
		present[r.CommitID] = true
	}

	rows := make([]GraphRow, len(revs))
	var lanes []activeLane
	nextColor := 0

	for i, rev := range revs {
		row := GraphRow{Style: nodeStyleFor(rev)}

		// 2. 匹配所有指向当前提交的活动泳道（合并入边），否则分配空闲泳道。
		var matched []int
		for col, l := range lanes {
			if l.commitID == rev.CommitID {
				matched = append(matched, col)
			}
		}

		if len(matched) > 0 {
			row.Column = matched[0]
			row.ColorIdx = lanes[row.Column].colorIdx
			for _, col := range matched {
				row.InEdges = append(row.InEdges, GraphEdge{
					FromCol:  col,
					ToCol:    row.Column,
					ColorIdx: lanes[col].colorIdx,
				})
				if col != row.Column {
					lanes[col] = activeLane{}
				}
			}
		} else {
			row.Column = findFreeLane(lanes)
			if row.Column == len(lanes) {
				lanes = append(lanes, activeLane{})
			}
			row.ColorIdx = allocLaneColor(&nextColor)
			lanes[row.Column] = activeLane{commitID: rev.CommitID, colorIdx: row.ColorIdx}
		}

		// 3. 收集未命中当前提交的直通泳道。
		collectPassLanes(lanes, &row)
		maxCols := max(len(lanes), row.Column+1)

		// 4. 路由指向第一父提交和其余合并父提交的出边。
		if len(rev.Parents) == 0 {
			lanes[row.Column] = activeLane{}
		} else {
			firstParent := rev.Parents[0]
			existingCol := findLaneForCommit(lanes, firstParent, row.Column)
			if existingCol >= 0 {
				row.OutEdges = append(row.OutEdges, GraphEdge{
					FromCol:  row.Column,
					ToCol:    existingCol,
					ColorIdx: row.ColorIdx,
					Elided:   !present[firstParent],
				})
				lanes[row.Column] = activeLane{}
			} else {
				lanes[row.Column] = activeLane{
					commitID: firstParent,
					colorIdx: row.ColorIdx,
				}
				row.OutEdges = append(row.OutEdges, GraphEdge{
					FromCol:  row.Column,
					ToCol:    row.Column,
					ColorIdx: row.ColorIdx,
					Elided:   !present[firstParent],
				})
			}

			for _, parentID := range rev.Parents[1:] {
				targetCol := findLaneForCommit(lanes, parentID, -1)
				if targetCol >= 0 {
					row.OutEdges = append(row.OutEdges, GraphEdge{
						FromCol:  row.Column,
						ToCol:    targetCol,
						ColorIdx: lanes[targetCol].colorIdx,
						IsMerge:  true,
						Elided:   !present[parentID],
					})
					continue
				}
				newCol := findFreeLane(lanes)
				c := allocLaneColor(&nextColor)
				if newCol == len(lanes) {
					lanes = append(lanes, activeLane{})
				}
				lanes[newCol] = activeLane{commitID: parentID, colorIdx: c}
				row.OutEdges = append(row.OutEdges, GraphEdge{
					FromCol:  row.Column,
					ToCol:    newCol,
					ColorIdx: c,
					IsMerge:  true,
					Elided:   !present[parentID],
				})
			}
		}

		// 5. 终止被省略的边并裁剪末尾空泳道，使 MaxCols 能在合并后回缩。
		lanes, maxCols = finalizeRowLanes(lanes, &row, maxCols)
		row.MaxCols = maxCols
		rows[i] = row
	}

	return rows
}

func collectPassLanes(lanes []activeLane, row *GraphRow) {
	for col, l := range lanes {
		if col != row.Column && l.commitID != "" {
			row.PassLanes = append(row.PassLanes, GraphLane{
				Column:   col,
				ColorIdx: l.colorIdx,
			})
		}
	}
}

func finalizeRowLanes(ls []activeLane, row *GraphRow, maxCols int) ([]activeLane, int) {
	// 被省略的边在当前行终止，绝不会变成直通泳道。
	for _, edge := range row.OutEdges {
		maxCols = max(maxCols, edge.ToCol+1)
		if edge.Elided {
			ls[edge.ToCol] = activeLane{}
		}
	}
	for len(ls) > 0 && ls[len(ls)-1].commitID == "" {
		ls = ls[:len(ls)-1]
	}
	return ls, max(maxCols, len(ls), row.Column+1)
}

func allocLaneColor(nextColor *int) int {
	c := *nextColor % 8
	*nextColor++
	return c
}

func nodeStyleFor(r Revision) NodeStyle {
	switch {
	case r.Root:
		return NodeRoot
	case r.CurrentWorkingCopy:
		return NodeWorkingCopy
	case r.Conflict:
		return NodeConflict
	case r.Immutable:
		return NodeImmutable
	case r.Empty:
		return NodeEmpty
	default:
		return NodeNormal
	}
}

func findFreeLane(lanes []activeLane) int {
	for i, l := range lanes {
		if l.commitID == "" {
			return i
		}
	}
	return len(lanes)
}

func findLaneForCommit(lanes []activeLane, commitID string, skipCol int) int {
	for i, l := range lanes {
		if i != skipCol && l.commitID == commitID {
			return i
		}
	}
	return -1
}
