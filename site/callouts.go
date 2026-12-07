package site

import (
	"bytes"
	"html/template"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// kindCallout identifies a transformed blockquote callout node.
var kindCallout = ast.NewNodeKind("Callout")

// calloutNode renders as a styled callout block.
type calloutNode struct {
	ast.BaseBlock

	Variant string // "note", "tip", "warning", ...
}

func (n *calloutNode) Kind() ast.NodeKind { return kindCallout }

func (n *calloutNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

// calloutTransformer rewrites blockquotes beginning with [!TYPE] into
// callout blocks.
type calloutTransformer struct{}

func (calloutTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	src := reader.Source()

	targets := []*ast.Blockquote{}

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if bq, ok := n.(*ast.Blockquote); ok && entering {
			targets = append(targets, bq)
		}

		return ast.WalkContinue, nil
	})

	for _, bq := range targets {
		variant, ok := detectCallout(bq, src)
		if !ok {
			continue
		}

		node := &calloutNode{Variant: variant}

		for c := bq.FirstChild(); c != nil; {
			next := c.NextSibling()
			node.AppendChild(node, c)
			c = next
		}

		parent := bq.Parent()
		parent.ReplaceChild(parent, bq, node)
	}
}

// detectCallout reports the callout variant when the blockquote's first
// source line opens with a [!TYPE] marker, stripping the marker from
// the inline children (it may span several text nodes).
func detectCallout(bq *ast.Blockquote, src []byte) (string, bool) {
	para, ok := bq.FirstChild().(*ast.Paragraph)
	if !ok {
		return "", false
	}

	lines := para.Lines()
	if lines.Len() == 0 {
		return "", false
	}

	seg := lines.At(0)
	line := seg.Value(src)

	if !bytes.HasPrefix(line, []byte("[!")) {
		return "", false
	}

	end := bytes.IndexByte(line, ']')
	if end < 0 {
		return "", false
	}

	variant := strings.ToLower(string(line[2:end]))
	if variant == "" {
		return "", false
	}

	strip := end + 1
	if strip < len(line) && line[strip] == ' ' {
		strip++
	}

	stripLeadingText(para, seg.Start+strip)

	return variant, true
}

// stripLeadingText removes inline text up to markerEnd (a source offset),
// trimming or deleting the leading text nodes the marker spans.
func stripLeadingText(para ast.Node, markerEnd int) {
	for c := para.FirstChild(); c != nil; {
		next := c.NextSibling()

		txt, ok := c.(*ast.Text)
		if !ok {
			return
		}

		switch {
		case txt.Segment.Stop <= markerEnd:
			para.RemoveChild(para, txt)
		case txt.Segment.Start < markerEnd:
			txt.Segment = text.NewSegment(markerEnd, txt.Segment.Stop)

			return
		default:
			return
		}

		c = next
	}
}

type calloutRenderer struct{}

func (r *calloutRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindCallout, r.render)
}

func (r *calloutRenderer) render(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*calloutNode)

	if entering {
		// goldmark buffers renderer writes and Render returns Flush's
		// error, so there is nothing useful to do with a per-fragment
		// failure here.
		w.WriteString(`<div class="callout callout--`)      //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
		w.WriteString(template.HTMLEscapeString(n.Variant)) //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
		w.WriteString(`">`)                                 //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
	} else {
		w.WriteString(`</div>`) //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
	}

	return ast.WalkContinue, nil
}

type calloutExtender struct{}

// Callouts returns the goldmark extension that turns
// "> [!NOTE]" blockquotes into styled callout blocks. Pass it through
// content.Markdown.Extensions.
func Callouts() goldmark.Extender { return calloutExtender{} }

func (calloutExtender) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithASTTransformers(util.Prioritized(calloutTransformer{}, 100)))
	m.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(&calloutRenderer{}, 100)))
}
