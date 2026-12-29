package texview

import (
	"container/list"
	"context"

	"github.com/ggstaxx/ggtex"
	"github.com/ironpark/ggui"
)

// Result is a formula as a Cache has it: laid out, or Err, why it is not;
// neither while it is being laid out.
type Result struct {
	Formula *ggtex.Formula
	Err     error
}

// Cache lays formulas out off the window's goroutine and keeps them, by
// their TeX: a formula is laid out once, whatever size and color it is
// drawn in, and a page drawn again finds its formulas as they were. Its
// methods are for the window's goroutine.
type Cache struct {
	typesetter ggtex.Typesetter
	post       func(func(ggui.UI)) bool
	limit      int
	kept       *list.List // of *entry, the last used first
	entries    map[key]*list.Element
}

type key struct {
	tex     string
	display bool
}

type entry struct {
	key    key
	result *ggui.StateValue[Result]
}

// NewCache makes a Cache of formulas t lays out, which keeps limit of
// them, those used longest ago let go of first. post takes a formula laid
// out back to the window's goroutine: the Post of a ggui.Port, an app's
// or a window's.
func NewCache(t ggtex.Typesetter, post func(func(ggui.UI)) bool, limit int) *Cache {
	if limit < 1 {
		panic("texview: NewCache requires a limit of at least 1")
	}
	return &Cache{typesetter: t, post: post, limit: limit, kept: list.New(), entries: map[key]*list.Element{}}
}

// Get is the formula tex lays out, display as ggtex.Typesetter has it: to
// be followed, as it is empty until the formula is laid out.
func (c *Cache) Get(tex string, display bool) *ggui.StateValue[Result] {
	k := key{tex, display}
	if el, ok := c.entries[k]; ok {
		c.kept.MoveToFront(el)
		return el.Value.(*entry).result
	}
	e := &entry{key: k, result: ggui.State(Result{})}
	c.entries[k] = c.kept.PushFront(e)
	for c.kept.Len() > c.limit {
		last := c.kept.Back()
		c.kept.Remove(last)
		delete(c.entries, last.Value.(*entry).key)
	}
	go func() {
		f, err := c.typesetter.Typeset(context.Background(), tex, display)
		c.post(func(u ggui.UI) { u.Set(e.result, Result{Formula: f, Err: err}) })
	}()
	return e.result
}
