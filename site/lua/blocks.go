package lua

import (
	"bytes"
	"fmt"
	"strings"
	"sync"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// BlockContext is one block invocation's data.
type BlockContext struct {
	// Name is the block name: :::name → "name".
	Name string

	// Args is the remainder of the opening line, verbatim.
	Args string

	// Body is the block's inner markdown source.
	Body string
}

// BlockFunc renders one block to HTML.
type BlockFunc func(ctx BlockContext) (string, error)

// Blocks is a registry of block handlers plus the goldmark extension that
// dispatches to them.
type Blocks struct {
	mu       sync.RWMutex
	handlers map[string]BlockFunc
}

// NewBlocks returns an empty registry.
func NewBlocks() *Blocks {
	return &Blocks{handlers: map[string]BlockFunc{}}
}

// Clone returns an independent registry with the same block handlers. A
// profile reload can preserve explicit Go handlers while scripts re-register
// into a fresh registry instead of mutating the caller's set.
func (b *Blocks) Clone() *Blocks {
	if b == nil {
		return nil
	}

	b.mu.RLock()
	defer b.mu.RUnlock()

	out := NewBlocks()
	for name, fn := range b.handlers {
		out.handlers[name] = fn
	}

	return out
}

// Register adds (or replaces) a handler.
func (b *Blocks) Register(name string, fn BlockFunc) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.handlers[name] = fn
}

// Handler returns the handler for name.
func (b *Blocks) Handler(name string) (BlockFunc, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	fn, ok := b.handlers[name]

	return fn, ok
}

// Names lists the registered block names, sorted.
func (b *Blocks) Names() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()

	names := make([]string, 0, len(b.handlers))
	for name := range b.handlers {
		names = append(names, name)
	}

	sortStrings(names)

	return names
}

// kindBlock identifies a rendered :::block node.
var kindBlock = ast.NewNodeKind("LuaBlock")

// luaBlock is the AST node for one :::name block.
type luaBlock struct {
	ast.BaseBlock

	Name    string
	Args    string
	Content []text.Segment
}

func (n *luaBlock) Kind() ast.NodeKind { return kindBlock }

func (n *luaBlock) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"name": n.Name, "args": n.Args}, nil)
}

// body reassembles the block's captured source lines.
func (n *luaBlock) body(src []byte) string {
	var b bytes.Buffer

	for _, seg := range n.Content {
		b.Write(seg.Value(src))
	}

	return strings.TrimRight(b.String(), "\n")
}

// blockParser parses :::name args … ::: fences.
type blockParser struct{}

func (blockParser) Trigger() []byte { return []byte{':'} }

func (blockParser) Open(_ ast.Node, reader text.Reader, _ parser.Context) (ast.Node, parser.State) {
	line, seg := reader.PeekLine()

	if len(line) < 4 || !bytes.HasPrefix(line, []byte(":::")) {
		return nil, parser.NoChildren
	}

	rest := strings.TrimSpace(string(line[3:]))
	if rest == "" || isFence(rest) {
		return nil, parser.NoChildren // a bare ::: closes, never opens
	}

	// A bare ":::" line would be ambiguous with the closing fence when a
	// block contains one; require at least a name.
	name, args, _ := strings.Cut(rest, " ")
	if name == "" || strings.HasPrefix(name, ":") {
		return nil, parser.NoChildren
	}

	_ = seg // the framework advances past the opening line

	return &luaBlock{Name: name, Args: strings.TrimSpace(args)}, parser.NoChildren
}

func (blockParser) Continue(node ast.Node, reader text.Reader, _ parser.Context) parser.State {
	line, seg := reader.PeekLine()

	if isFence(strings.TrimSpace(string(line))) {
		reader.AdvanceToEOL()

		return parser.Close
	}

	// Keep the line; the framework advances past consumed lines.
	content := text.NewSegment(seg.Start, seg.Stop)
	content.ForceNewline = true

	block := node.(*luaBlock)
	block.Content = append(block.Content, content)

	return parser.Continue | parser.NoChildren
}

func (blockParser) Close(ast.Node, text.Reader, parser.Context) {}

func (blockParser) CanInterruptParagraph() bool { return true }

func (blockParser) CanAcceptIndentedLine() bool { return false }

// isFence reports whether s is a pure colon fence (":::" or longer).
func isFence(s string) bool {
	if len(s) < 3 {
		return false
	}

	for _, r := range s {
		if r != ':' {
			return false
		}
	}

	return true
}

// blockRenderer runs the registered handler and writes its HTML verbatim.
type blockRenderer struct{ blocks *Blocks }

func (r *blockRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindBlock, r.render)
}

func (r *blockRenderer) render(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}

	n := node.(*luaBlock)

	fn, ok := r.blocks.Handler(n.Name)
	if !ok {
		return ast.WalkStop, fmt.Errorf("site/lua: no handler registered for block %q (registered: %v)", n.Name, r.blocks.Names())
	}

	html, err := fn(BlockContext{Name: n.Name, Args: n.Args, Body: n.body(src)})
	if err != nil {
		return ast.WalkStop, fmt.Errorf("site/lua: block %q: %w", n.Name, err)
	}

	if _, err := w.WriteString(html); err != nil {
		return ast.WalkStop, err
	}

	return ast.WalkSkipChildren, nil
}

// Extension returns the goldmark extension dispatching ::: blocks to the
// registry. Pass it through site.Options.Extensions, export.Options.Extensions,
// or view.Markdown.Extensions so blocks render through the shared Markdown
// pipeline on every build path.
func (b *Blocks) Extension() goldmark.Extender { return &blockExtender{blocks: b} }

type blockExtender struct{ blocks *Blocks }

func (e *blockExtender) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithBlockParsers(util.Prioritized(blockParser{}, 100)))
	m.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(&blockRenderer{blocks: e.blocks}, 100)))
}

// sortStrings sorts in place (avoids importing sort for one call site).
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
