// Package texview draws a formula a ggtex.Typesetter laid out, on the
// canvas in KaTeX's fonts, as text is drawn: nothing is made a picture
// of, so a formula is sharp at any scale, takes the color of the text
// around it and grows with the text scale as that text does.
//
// View is the widget; a Cache lays formulas out off the window's
// goroutine and keeps them.
package texview

import (
	"embed"
	"image/color"

	"github.com/ggstaxx/ggtex"
	"github.com/ironpark/ggui"
)

// fontFiles are KaTeX's fonts, which a formula is laid out in.
//
//go:embed fonts/KaTeX_*.ttf
var fontFiles embed.FS

// fonts are KaTeX's, by the name an Item has for each, as "Math-Italic";
// nil for a name that is not one of them: the interface's font draws what
// is in it. They are loaded on the window's goroutine, which paints.
var fonts = map[string]*ggui.Font{}

// font is the font of the name an Item gives.
func font(name string) *ggui.Font {
	if f, ok := fonts[name]; ok {
		return f
	}
	var f *ggui.Font
	if data, err := fontFiles.ReadFile("fonts/KaTeX_" + name + ".ttf"); err == nil {
		if f, err = ggui.LoadFont(data); err == nil {
			f.NoFallback()
		}
	}
	fonts[name] = f
	return f
}

// Options say how a formula is drawn.
type Options struct {
	// Size is the formula's em, as a Text's size is: the text scale around
	// the formula multiplies it as it does the text's.
	Size float64
	// Ink is the color of what the TeX gives none, an EnvColor or any
	// other; nil is black.
	Ink color.Color
	// Label is what the formula is read out as, its TeX say: drawn, it has
	// no words of its own. Empty leaves it unannounced.
	Label string
}

// View is the formula f drawn: a widget as large as the formula, with its
// baseline, so that a line of text sets it among its words.
func View(f *ggtex.Formula, o Options) ggui.Widget {
	if o.Ink == nil {
		o.Ink = color.Black
	}
	return ggui.Leaf(func(l *ggui.Layout, c ggui.Constraints) ggui.Size {
		em := o.Size * l.Env().TextScale()
		l.Present()
		l.Baseline(f.Height * em)
		return c.Constrain(ggui.Sz(f.Width*em, (f.Height+f.Depth)*em))
	}, func(p *ggui.Paint) {
		dst, r, env := p.Canvas(), p.Rect(), p.Env()
		if o.Label != "" {
			dst.Leaf(r, ggui.SemanticsNode{Role: ggui.RoleImage, Name: o.Label})
		}
		paint(dst, r.Origin, f, o.Size*env.TextScale(), ggui.ResolveColor(o.Ink, env))
	})
}

// paint draws f with its top left corner at origin, em to its em, what
// the TeX gives no color in ink.
func paint(dst *ggui.Canvas, origin ggui.Point, f *ggtex.Formula, em float64, ink color.Color) {
	at := func(x, y float64) ggui.Point { return ggui.Pt(origin.X+x*em, origin.Y+y*em) }
	// No thinner than a pixel of the screen: a rule thinner than one is gray.
	hairline := 1 / dst.Scale()
	for i := range f.Items {
		it := &f.Items[i]
		var col color.Color = it.Color.NRGBA
		if it.Color.Ink {
			col = ink
		}
		switch it.Kind {
		case ggtex.Glyph:
			// Text is drawn from its line's top, and a glyph is placed by
			// its baseline.
			face, size, p := font(it.Font), it.Size*em, at(it.X, it.Y)
			dst.DrawText(string(it.Char), face, size, ggui.Pt(p.X, p.Y-dst.TextAscent(face, size)), col)
		case ggtex.Line:
			t, w := max(it.Thickness*em, hairline), it.Width*em
			p := at(it.X, it.Y)
			p.Y -= t / 2
			if !it.Dashed {
				dst.FillRect(ggui.Rct(p, ggui.Sz(w, t)), col)
				break
			}
			for x := 0.0; x < w; x += 6 * t {
				dst.FillRect(ggui.Rct(ggui.Pt(p.X+x, p.Y), ggui.Sz(min(3*t, w-x), t)), col)
			}
		case ggtex.Rect:
			dst.FillRect(ggui.Rct(at(it.X, it.Y), ggui.Sz(it.Width*em, it.Height*em)), col)
		case ggtex.Path:
			path := outline(it, at)
			if it.Fill {
				dst.FillPath(path, col)
			} else {
				dst.StrokePath(path, max(0.04*em, hairline), col)
			}
		}
	}
}

// outline is a Path item's outline where at puts it.
func outline(it *ggtex.Item, at func(x, y float64) ggui.Point) *ggui.Path {
	path := &ggui.Path{}
	for _, s := range it.Path {
		p := at(it.X+s.X, it.Y+s.Y)
		p1, p2 := at(it.X+s.X1, it.Y+s.Y1), at(it.X+s.X2, it.Y+s.Y2)
		switch s.Op {
		case ggtex.MoveTo:
			path.MoveTo(p.X, p.Y)
		case ggtex.LineTo:
			path.LineTo(p.X, p.Y)
		case ggtex.QuadTo:
			path.QuadTo(p1.X, p1.Y, p.X, p.Y)
		case ggtex.CubicTo:
			path.CubicTo(p1.X, p1.Y, p2.X, p2.Y, p.X, p.Y)
		case ggtex.Close:
			path.Close()
		}
	}
	return path
}
