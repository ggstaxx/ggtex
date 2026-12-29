// Package ratex typesets TeX mathematics with RaTeX, a port of KaTeX to
// Rust, compiled to WebAssembly and run in the process by wazero: no cgo
// and no library to install. A formula reads as it does on GitHub and in a
// browser.
//
// The first formula an Engine lays out compiles the WebAssembly module,
// which takes the better part of a second; Warm does it ahead, and with
// Options.CacheDir set the compiled code is kept, so that only the first
// start on a machine compiles it. A formula after that takes a fraction of
// a millisecond.
//
// An Engine lays one formula out at a time.
package ratex

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/ggstaxx/ggtex"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// module is the crate in build built, which its build.sh does.
//
//go:embed ratex.wasm
var module []byte

const (
	// DefaultTimeout bounds how long one formula is laid out for.
	DefaultTimeout = 3 * time.Second
	// MaxSource bounds a formula's TeX, in bytes.
	MaxSource = 16 << 10
	// maxPages bounds RaTeX's memory, in pages of 64 KiB: 256 MiB.
	maxPages = 1 << 12
)

// Options configure an Engine.
type Options struct {
	// CacheDir is a directory to keep the compiled engine in, so that only
	// the first start on a machine compiles it. Empty compiles on every
	// start, as does a directory that cannot be used.
	CacheDir string
	// Timeout bounds how long one formula is laid out for; zero is
	// DefaultTimeout.
	Timeout time.Duration
}

// Engine is RaTeX. It is a ggtex.Typesetter.
type Engine struct {
	timeout  time.Duration
	cacheDir string

	// mu guards what follows, and has one formula laid out at a time.
	mu       sync.Mutex
	compiled *compiled // nil until a formula needs it
	inst     *instance // nil until a formula needs it, and after one trapped
	closed   bool
}

var _ ggtex.Typesetter = (*Engine)(nil)

// compiled is the module, ready to be instantiated.
type compiled struct {
	runtime wazero.Runtime
	module  wazero.CompiledModule
	cache   wazero.CompilationCache // nil without a CacheDir
}

// instance is RaTeX started.
type instance struct {
	module              api.Module
	alloc, free, layout api.Function
}

var errClosed = errors.New("ratex: the engine is closed")

// New makes an Engine, which costs nothing until its first formula or
// Warm.
func New(o Options) *Engine {
	e := &Engine{timeout: o.Timeout, cacheDir: o.CacheDir}
	if e.timeout <= 0 {
		e.timeout = DefaultTimeout
	}
	return e
}

// compile compiles the module, keeping what it compiles in cacheDir
// unless that is empty. A directory that cannot be used, one that cannot
// be written to or whose files are not what was kept there, is done
// without: the module is then compiled as with none.
func compile(cacheDir string) (*compiled, error) {
	if cacheDir != "" {
		if c, err := compileKeeping(cacheDir); err == nil {
			return c, nil
		}
	}
	return compileWith(nil)
}

// compileKeeping compiles the module with what it compiles kept in dir.
func compileKeeping(dir string) (*compiled, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	cache, err := wazero.NewCompilationCacheWithDir(dir)
	if err != nil {
		return nil, err
	}
	return compileWith(cache)
}

// compileWith compiles the module with cache, which it closes with what
// it makes; nil is no cache.
func compileWith(cache wazero.CompilationCache) (*compiled, error) {
	ctx := context.Background()
	// A formula that is not done in time is interrupted where it is.
	config := wazero.NewRuntimeConfig().WithMemoryLimitPages(maxPages).WithCloseOnContextDone(true)
	if cache != nil {
		config = config.WithCompilationCache(cache)
	}
	c := &compiled{runtime: wazero.NewRuntimeWithConfig(ctx, config), cache: cache}
	var err error
	if c.module, err = c.runtime.CompileModule(ctx, module); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *compiled) close() error {
	ctx := context.Background()
	err := c.runtime.Close(ctx)
	if c.cache != nil {
		err = errors.Join(err, c.cache.Close(ctx))
	}
	return err
}

// Warm makes the Engine ready, so that the first formula does not wait
// for the module to compile.
func (e *Engine) Warm() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.start()
}

// Close frees the Engine, which lays nothing out any more.
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil
	}
	e.closed = true
	e.inst = nil
	if e.compiled == nil {
		return nil
	}
	return e.compiled.close()
}

// start is RaTeX instantiated, when it is not.
func (e *Engine) start() error {
	if e.closed {
		return errClosed
	}
	if e.inst != nil {
		return nil
	}
	if e.compiled == nil {
		c, err := compile(e.cacheDir)
		if err != nil {
			return fmt.Errorf("ratex: compile: %w", err)
		}
		e.compiled = c
	}
	c := e.compiled
	// The module imports nothing, and is given nothing: no files, clock or
	// randomness.
	mod, err := c.runtime.InstantiateModule(context.Background(), c.module, wazero.NewModuleConfig().WithName(""))
	if err != nil {
		return fmt.Errorf("ratex: start: %w", err)
	}
	e.inst = &instance{
		module: mod,
		alloc:  mod.ExportedFunction("ratex_alloc"),
		free:   mod.ExportedFunction("ratex_free"),
		layout: mod.ExportedFunction("ratex_layout"),
	}
	return nil
}

// Typeset implements ggtex.Typesetter. A formula longer than MaxSource, or
// one not laid out within the Engine's timeout, is refused as a
// *ggtex.SyntaxError is; ctx ending is ctx's error.
func (e *Engine) Typeset(ctx context.Context, tex string, display bool) (*ggtex.Formula, error) {
	if len(tex) > MaxSource {
		return nil, &ggtex.SyntaxError{Message: "the formula is too long"}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := e.start(); err != nil {
		return nil, err
	}
	timed, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	out, err := e.inst.call(timed, tex, display)
	if err != nil {
		// An instance that trapped has its memory as the trap left it, and
		// one interrupted is closed: the next formula starts another.
		e.inst.module.Close(context.Background())
		e.inst = nil
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case timed.Err() != nil:
			return nil, &ggtex.SyntaxError{Message: "the formula took too long to lay out"}
		}
		return nil, &ggtex.SyntaxError{Message: "the formula could not be laid out: " + err.Error()}
	}
	if out[0] != '+' {
		return nil, &ggtex.SyntaxError{Message: string(out[1:])}
	}
	f, err := decode(out[1:])
	if err != nil {
		return nil, fmt.Errorf("ratex: display list: %w", err)
	}
	return f, nil
}

// call is what ratex_layout answers for tex: "+" and a display list, or
// "-" and what is wrong with tex.
func (i *instance) call(ctx context.Context, tex string, display bool) ([]byte, error) {
	n := uint64(len(tex))
	res, err := i.alloc.Call(ctx, n)
	if err != nil {
		return nil, err
	}
	in := res[0]
	mem := i.module.Memory()
	if !mem.WriteString(uint32(in), tex) {
		return nil, errors.New("no room for the formula")
	}
	var shown uint64
	if display {
		shown = 1
	}
	if res, err = i.layout.Call(ctx, in, n, shown); err != nil {
		return nil, err
	}
	if _, err := i.free.Call(ctx, in, n); err != nil {
		return nil, err
	}
	at, size := uint32(res[0]>>32), uint32(res[0])
	view, ok := mem.Read(at, size)
	if !ok || size == 0 {
		return nil, errors.New("no answer")
	}
	out := bytes.Clone(view)
	if _, err := i.free.Call(ctx, uint64(at), uint64(size)); err != nil {
		return nil, err
	}
	return out, nil
}
