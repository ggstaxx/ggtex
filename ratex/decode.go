package ratex

import (
	"encoding/json"
	"fmt"
	"image/color"

	"github.com/ggstaxx/ggtex"
)

// ink is the color RaTeX is told to give what the TeX gives none (INK, in
// the crate), which says so: no formula asks for it.
var ink = color.NRGBA{1, 2, 3, 0xff}

// What RaTeX writes: its display list as JSON, in ems.
type (
	displayList struct {
		Items                []displayItem
		Width, Height, Depth float64
	}
	displayItem struct {
		Type      string
		X, Y      float64
		Scale     float64
		Font      string
		CharCode  rune `json:"char_code"`
		Color     struct{ R, G, B, A float64 }
		Width     float64
		Height    float64
		Thickness float64
		Dashed    bool
		Fill      bool
		Commands  []struct {
			Type                 string
			X, Y, X1, Y1, X2, Y2 float64
		}
	}
)

var ops = map[string]ggtex.Op{
	"MoveTo":  ggtex.MoveTo,
	"LineTo":  ggtex.LineTo,
	"QuadTo":  ggtex.QuadTo,
	"CubicTo": ggtex.CubicTo,
	"Close":   ggtex.Close,
}

// decode reads a display list as a Formula.
func decode(data []byte) (*ggtex.Formula, error) {
	var l displayList
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, err
	}
	f := &ggtex.Formula{Items: make([]ggtex.Item, len(l.Items)), Width: l.Width, Height: l.Height, Depth: l.Depth}
	for i, it := range l.Items {
		part := func(v float64) uint8 { return uint8(min(max(v, 0), 1)*255 + 0.5) }
		c := color.NRGBA{part(it.Color.R), part(it.Color.G), part(it.Color.B), part(it.Color.A)}
		item := ggtex.Item{X: it.X, Y: it.Y, Color: ggtex.Color{Ink: c == ink, NRGBA: c}}
		switch it.Type {
		case "GlyphPath":
			item.Kind, item.Char, item.Font, item.Size = ggtex.Glyph, it.CharCode, it.Font, it.Scale
		case "Line":
			item.Kind, item.Width, item.Thickness, item.Dashed = ggtex.Line, it.Width, it.Thickness, it.Dashed
		case "Rect":
			item.Kind, item.Width, item.Height = ggtex.Rect, it.Width, it.Height
		case "Path":
			item.Kind, item.Fill = ggtex.Path, it.Fill
			item.Path = make([]ggtex.Segment, len(it.Commands))
			for j, c := range it.Commands {
				op, ok := ops[c.Type]
				if !ok {
					return nil, fmt.Errorf("a path's %q", c.Type)
				}
				item.Path[j] = ggtex.Segment{Op: op, X: c.X, Y: c.Y, X1: c.X1, Y1: c.Y1, X2: c.X2, Y2: c.Y2}
			}
		default:
			return nil, fmt.Errorf("an item's %q", it.Type)
		}
		f.Items[i] = item
	}
	return f, nil
}
