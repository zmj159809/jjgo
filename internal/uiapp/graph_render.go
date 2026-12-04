package uiapp

import (
	"github.com/egoist/mygo/ui"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
)

const (
	graphLaneSpacing float32 = 14
	graphLeftPad     float32 = 10
	graphStrokeWidth float32 = 1.75
)

func graphColumnWidth(rows []jj.GraphRow) float32 {
	maxCols := 1
	for _, r := range rows {
		if r.MaxCols > maxCols {
			maxCols = r.MaxCols
		}
	}
	if maxCols > 8 {
		maxCols = 8
	}
	w := graphLeftPad*2 + float32(maxCols-1)*graphLaneSpacing + 8
	if w < 52 {
		w = 52
	}
	return w
}

func laneColor(th theme.AppTheme, idx int) ui.Color {
	if idx < 0 {
		idx = -idx
	}
	return th.GraphLanes[idx%len(th.GraphLanes)]
}

func laneX(bounds ui.Rect, col int) float32 {
	return bounds.X + graphLeftPad + float32(col)*graphLaneSpacing
}

func drawGraphCell(p *ui.Painter, bounds ui.Rect, row jj.GraphRow, th theme.AppTheme) {
	if row.Style == jj.NodeWorkingCopy {
		p.Fill(ui.Rect{X: bounds.X, Y: bounds.Y + 2, W: 3, H: bounds.H - 4}, th.WorkingCopy, 1.5)
	}

	topY := bounds.Y
	botY := bounds.Y + bounds.H
	midY := bounds.Y + bounds.H*0.5

	// 1. Vertical pass-through lanes.
	for _, lane := range row.PassLanes {
		x := laneX(bounds, lane.Column)
		p.Line(x, topY, x, botY, graphStrokeWidth, laneColor(th, lane.ColorIdx))
	}

	// 2. Incoming edges from top edge to commit node center.
	nodeX := laneX(bounds, row.Column)
	for _, e := range row.InEdges {
		fromX := laneX(bounds, e.FromCol)
		c := laneColor(th, e.ColorIdx)
		if e.FromCol == e.ToCol {
			p.Line(fromX, topY, nodeX, midY, graphStrokeWidth, c)
		} else {
			drawBezierConnector(p, fromX, topY, nodeX, midY, graphStrokeWidth, c)
		}
	}

	// 3. Outgoing edges from commit node center to bottom edge.
	for _, e := range row.OutEdges {
		toX := laneX(bounds, e.ToCol)
		c := laneColor(th, e.ColorIdx)
		endY := botY
		if e.Elided {
			endY = midY + (botY-midY)*0.72
			c = c.Alpha(0.55)
		}
		if e.FromCol == e.ToCol {
			p.Line(nodeX, midY, toX, endY, graphStrokeWidth, c)
		} else {
			drawBezierConnector(p, nodeX, midY, toX, endY, graphStrokeWidth, c)
		}
	}

	// 4. Commit node marker.
	drawGraphNode(p, nodeX, midY, row, th)
}

func drawBezierConnector(p *ui.Painter, x0, y0, x1, y1, width float32, c ui.Color) {
	const steps = 10
	pts := make([][2]float32, 0, steps+1)
	cy := (y0 + y1) * 0.5
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		u := 1 - t
		// Cubic Bezier with vertical tangents: P0=(x0,y0), P1=(x0,cy), P2=(x1,cy), P3=(x1,y1)
		x := u*u*u*x0 + 3*u*u*t*x0 + 3*u*t*t*x1 + t*t*t*x1
		y := u*u*u*y0 + 3*u*u*t*cy + 3*u*t*t*cy + t*t*t*y1
		pts = append(pts, [2]float32{x, y})
	}
	p.StrokePolyline(pts, width, c)
}

func drawGraphNode(p *ui.Painter, cx, cy float32, row jj.GraphRow, th theme.AppTheme) {
	c := laneColor(th, row.ColorIdx)
	bg := th.UI.Background

	switch row.Style {
	case jj.NodeWorkingCopy:
		const r float32 = 6.0
		const rHalo float32 = 9.0
		p.Fill(ui.Rect{X: cx - rHalo, Y: cy - rHalo, W: rHalo * 2, H: rHalo * 2}, th.WorkingCopy.Alpha(0.26), rHalo)
		p.Fill(ui.Rect{X: cx - r - 1.5, Y: cy - r - 1.5, W: (r + 1.5) * 2, H: (r + 1.5) * 2}, bg, r+1.5)
		p.Stroke(ui.Rect{X: cx - r, Y: cy - r, W: r * 2, H: r * 2}, th.WorkingCopy, r, 2.2)
		p.Fill(ui.Rect{X: cx - 3.0, Y: cy - 3.0, W: 6.0, H: 6.0}, th.WorkingCopy, 3.0)
	case jj.NodeConflict:
		const r float32 = 4.5
		p.Fill(ui.Rect{X: cx - r, Y: cy - r, W: r * 2, H: r * 2}, th.Conflict, r)
		p.Stroke(ui.Rect{X: cx - r - 1, Y: cy - r - 1, W: (r + 1) * 2, H: (r + 1) * 2}, bg, r+1, 1.2)
	case jj.NodeEmpty:
		const r float32 = 4.2
		p.Fill(ui.Rect{X: cx - r, Y: cy - r, W: r * 2, H: r * 2}, bg, r)
		p.Stroke(ui.Rect{X: cx - r, Y: cy - r, W: r * 2, H: r * 2}, c, r, 1.8)
	case jj.NodeRoot, jj.NodeImmutable:
		const r float32 = 4.6
		p.Fill(ui.Rect{X: cx - r - 1.2, Y: cy - r - 1.2, W: (r + 1.2) * 2, H: (r + 1.2) * 2}, bg, 2.5)
		p.Stroke(ui.Rect{X: cx - r, Y: cy - r, W: r * 2, H: r * 2}, th.Immutable, 2.2, 1.5)
		p.Fill(ui.Rect{X: cx - 2.0, Y: cy - 2.0, W: 4.0, H: 4.0}, th.Immutable, 1.0)
	default:
		const r float32 = 4.2
		p.Fill(ui.Rect{X: cx - r, Y: cy - r, W: r * 2, H: r * 2}, c, r)
	}
}
