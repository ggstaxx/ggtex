// Package ggtex typesets TeX mathematics for ggui: a Typesetter lays a
// formula out as a Formula, what to draw where, and package texview draws
// one on a canvas. This package imports neither ggui nor an engine;
// package ratex is the Typesetter there is.
package ggtex

import (
	"context"
	"image/color"
)

// Typesetter lays TeX mathematics out. It may be called from any
// goroutine.
type Typesetter interface {
	// Typeset lays tex out, to be drawn at any size and in any color:
	// display is a formula on lines of its own, set larger than one in a
	// line of text. A formula that is not TeX is a *SyntaxError.
	Typeset(ctx context.Context, tex string, display bool) (*Formula, error)
}

// SyntaxError is what is wrong with a formula's TeX, as the Typesetter
// says it.
type SyntaxError struct{ Message string }

func (e *SyntaxError) Error() string { return e.Message }

// Formula is a formula laid out, as what to draw where, in ems: Width
// wide, Height above its baseline and Depth below. Its origin is the left
// end of its top edge, y growing downward, so the baseline is at y =
// Height. It is not changed once made, and may be drawn in many places.
type Formula struct {
	Items                []Item
	Width, Height, Depth float64
}

// Kind says what an Item draws.
type Kind uint8

const (
	// Glyph is the character Char in Font at Size ems, its baseline
	// starting at X, Y.
	Glyph Kind = iota + 1
	// Line is a rule Width long and Thickness thick, centered on Y, from
	// X; Dashed, it is drawn in dashes.
	Line
	// Rect is a box Width by Height filled, its top left corner at X, Y.
	Rect
	// Path is the outline Path, from X, Y: filled if Fill, stroked if not.
	Path
)

// Item is one thing drawn, with the fields its Kind names.
type Item struct {
	Kind  Kind
	X, Y  float64
	Color Color

	// Of a Glyph. Font is one of KaTeX's by its name without the family,
	// as "Math-Italic"; another name is no font of KaTeX's, given to what
	// they lack, a formula's Korean or an emoji.
	Char rune
	Font string
	Size float64

	// Of a Line and a Rect.
	Width, Height float64
	Thickness     float64
	Dashed        bool

	// Of a Path.
	Path []Segment
	Fill bool
}

// Op says how a Segment goes on.
type Op uint8

const (
	// MoveTo starts an outline at X, Y.
	MoveTo Op = iota + 1
	// LineTo goes straight to X, Y.
	LineTo
	// QuadTo bends to X, Y by the control point X1, Y1.
	QuadTo
	// CubicTo bends to X, Y by the control points X1, Y1 and X2, Y2.
	CubicTo
	// Close goes back to where the outline started.
	Close
)

// Segment is a step of a Path's outline, with the points its Op names,
// each from the Item's X, Y.
type Segment struct {
	Op                   Op
	X, Y, X1, Y1, X2, Y2 float64
}

// Color is what an Item is drawn in: the color the TeX gives it, or Ink
// for what it gives none, which is drawn in the color of the text around
// the formula.
type Color struct {
	Ink bool
	color.NRGBA
}
