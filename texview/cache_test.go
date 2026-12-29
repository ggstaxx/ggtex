package texview

import (
	"context"
	"errors"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/ggstaxx/ggtex"
	"github.com/ironpark/ggui"
)

// counting lays out a formula as wide as its TeX is long, refuses "bad",
// and counts what it is asked for.
type counting struct {
	mu    sync.Mutex
	asked map[string]int
	done  chan struct{}
}

func (c *counting) Typeset(_ context.Context, tex string, _ bool) (*ggtex.Formula, error) {
	c.mu.Lock()
	c.asked[tex]++
	c.mu.Unlock()
	defer func() { c.done <- struct{}{} }()
	if tex == "bad" {
		return nil, &ggtex.SyntaxError{Message: "no TeX"}
	}
	return &ggtex.Formula{Width: float64(len(tex))}, nil
}

// A formula is laid out once and kept, an error as well; of more than the
// cache keeps, the one used longest ago is laid out again.
func TestCacheLaysAFormulaOutOnce(t *testing.T) {
	p := ggui.NewProbe(ggui.Empty(), ggui.Sz(10, 10))
	defer p.Close()
	p.Frame()
	ts := &counting{asked: map[string]int{}, done: make(chan struct{}, 16)}
	c := NewCache(ts, p.Port().Post, 2)

	// get is what the cache has for tex once it has been laid out, if it
	// is to be.
	get := func(tex string, laysOut bool) Result {
		t.Helper()
		var s *ggui.StateValue[Result]
		ggui.RunAction(func(ggui.UI) { s = c.Get(tex, false) })
		if laysOut {
			select {
			case <-ts.done:
			case <-time.After(10 * time.Second):
				t.Fatalf("%q was not laid out", tex)
			}
		}
		var r Result
		// The frame takes what was posted.
		for range 100 {
			p.Frame()
			ggui.RunAction(func(u ggui.UI) { r = u.Peek(s) })
			if r != (Result{}) || !laysOut {
				break
			}
			time.Sleep(time.Millisecond)
		}
		return r
	}

	if r := get("ab", true); r.Formula == nil || r.Formula.Width != 2 || r.Err != nil {
		t.Errorf("ab is %+v", r)
	}
	if r := get("ab", false); r.Formula == nil {
		t.Errorf("ab asked for again is %+v", r)
	}
	if _, ok := errors.AsType[*ggtex.SyntaxError](get("bad", true).Err); !ok {
		t.Errorf("what is not TeX has no syntax error")
	}
	get("bad", false)
	get("ab", false) // ab is now the last used,
	get("abc", true) // so this lets go of bad,
	get("ab", false) // not of ab,
	get("bad", true) // which is laid out again.
	if want := map[string]int{"ab": 1, "abc": 1, "bad": 2}; !maps.Equal(ts.asked, want) {
		t.Errorf("laid out %v times, want %v", ts.asked, want)
	}
}
