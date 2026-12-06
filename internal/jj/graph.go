package jj

// NodeStyle classifies how a commit node renders in the DAG graph column.
type NodeStyle uint8

const (
	NodeNormal NodeStyle = iota
	NodeWorkingCopy
	NodeEmpty
	NodeConflict
	NodeImmutable
	NodeRoot
)

// GraphLane represents a vertical pass-through lane across a row.
type GraphLane struct {
	Column   int
	ColorIdx int
}

// GraphEdge connects a lane on the upper or lower half of a row to a target lane.
type GraphEdge struct {
	FromCol  int
	ToCol    int
	ColorIdx int
	IsMerge  bool
	Elided   bool
}

// GraphRow holds computed DAG geometry for one revision row.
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

// BuildGraph assigns deterministic DAG lanes and edges for revisions in log order.
func BuildGraph(revs []Revision) []GraphRow {
	if len(revs) == 0 {
		return nil
	}

	present := make(map[string]bool, len(revs))
	for _, r := range revs {
		present[r.CommitID] = true
	}

	rows := make([]GraphRow, len(revs))
	var lanes []activeLane
	nextColor := 0
	allocColor := func() int {
		c := nextColor % 8
		nextColor++
		return c
	}

	for i, rev := range revs {
		row := GraphRow{
			Style: nodeStyleFor(rev),
		}

		// Find all active lanes expecting this commitID.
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
			row.ColorIdx = allocColor()
			lanes[row.Column] = activeLane{commitID: rev.CommitID, colorIdx: row.ColorIdx}
		}

		// All other non-empty lanes pass straight through this row.
		for col, l := range lanes {
			if col != row.Column && l.commitID != "" {
				row.PassLanes = append(row.PassLanes, GraphLane{
					Column:   col,
					ColorIdx: l.colorIdx,
				})
			}
		}

		maxCols := max(len(lanes), row.Column+1)

		// Route outgoing edges to parents.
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
				} else {
					newCol := findFreeLane(lanes)
					c := allocColor()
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
		}

		// Elided edges end on this row and never become pass-through lanes.
		for _, edge := range row.OutEdges {
			maxCols = max(maxCols, edge.ToCol+1)
			if edge.Elided {
				lanes[edge.ToCol] = activeLane{}
			}
		}
		// Trim trailing free lanes so MaxCols shrinks back after merges.
		for len(lanes) > 0 && lanes[len(lanes)-1].commitID == "" {
			lanes = lanes[:len(lanes)-1]
		}
		maxCols = max(maxCols, len(lanes), row.Column+1)
		row.MaxCols = maxCols
		rows[i] = row
	}

	return rows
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
