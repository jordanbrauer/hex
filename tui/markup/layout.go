package markup

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// NodeKind classifies a node in a parsed layout tree.
type NodeKind string

const (
	// NodeRegion is a fixed layout/container tag: screen, header, body,
	// footer, row, or col.
	NodeRegion NodeKind = "region"
	// NodeSlot is a named placeholder with optional fallback children.
	NodeSlot NodeKind = "slot"
	// NodeComponent is a fixed TUI component tag: console, hud, keyhints, or
	// panel.
	NodeComponent NodeKind = "component"
)

// Dimension is a static layout size attribute: either a positive number of
// terminal cells, "fill" to consume remaining space, or unset (auto).
type Dimension struct {
	// Cells is the fixed size in terminal cells. Zero means unset.
	Cells int
	// Fill requests all remaining space in the parent axis.
	Fill bool
}

// IsSet reports whether the dimension was constrained to cells or fill.
func (d Dimension) IsSet() bool {
	return d.Cells > 0 || d.Fill
}

// Constraints are the static layout constraints attached to a node.
type Constraints struct {
	// Width constrains horizontal size.
	Width Dimension
	// Height constrains vertical size.
	Height Dimension
	// Focus marks a component or slot as initially focused.
	Focus bool
}

// Node is one element of a slot-based layout tree. Tag is the fixed DSL tag
// name; ID, Name, Constraints, and Children carry its static attributes and
// nested slots/components.
type Node struct {
	// Kind classifies the node as region, slot, or component.
	Kind NodeKind
	// Tag is the fixed DSL tag name, e.g. "screen" or "console".
	Tag string
	// ID is the optional unique identifier from the id attribute.
	ID string
	// Name is the slot name for slot nodes; empty for other kinds.
	Name string
	// Constraints holds the static width/height/focus attributes.
	Constraints Constraints
	// Children holds nested layout nodes, or static slot fallback content.
	Children []*Node
}

// Layout is a validated, parsed slot-based XML layout tree rooted at a screen.
type Layout struct {
	// Root is the screen node at the top of the layout tree.
	Root *Node
}

var (
	layoutTags = map[string]bool{
		"screen": true,
		"header": true,
		"body":   true,
		"footer": true,
		"row":    true,
		"col":    true,
		"slot":   true,
	}
	componentTags = map[string]bool{
		"console":  true,
		"hud":      true,
		"keyhints": true,
		"panel":    true,
	}
)

// ParseLayout parses and validates a slot-based XML layout document. It accepts
// only the fixed layout tags (screen, header, body, footer, row, col, slot) and
// fixed component tags (console, hud, keyhints, panel) with static attributes,
// and returns clear errors for unknown tags/attributes or malformed layouts.
func ParseLayout(input string) (*Layout, error) {
	decoder := xml.NewDecoder(strings.NewReader(input))
	p := layoutParser{src: input, decoder: decoder}

	root, err := p.parse()
	if err != nil {
		return nil, err
	}

	layout := &Layout{Root: root}
	if err := layout.Validate(); err != nil {
		return nil, err
	}

	return layout, nil
}

// layoutParser carries the token stream and element stack for one ParseLayout
// call.
type layoutParser struct {
	src     string
	decoder *xml.Decoder
	root    *Node
	stack   []*Node
}

// parse decodes XML tokens until EOF and returns the root element.
func (p *layoutParser) parse() (*Node, error) {
	for {
		tok, err := p.decoder.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				if p.root == nil {
					return nil, errors.New("markup: layout: missing <screen> root")
				}

				return p.root, nil
			}

			return nil, fmt.Errorf("markup: layout: malformed XML: %w", err)
		}

		if err := p.token(tok); err != nil {
			return nil, err
		}
	}
}

// token dispatches one XML token to the parser.
func (p *layoutParser) token(tok xml.Token) error {
	switch t := tok.(type) {
	case xml.StartElement:
		return p.startElement(t)
	case xml.EndElement:
		p.endElement()

		return nil
	case xml.CharData:
		return p.charData(string(t))
	case xml.Comment, xml.ProcInst:
		return nil
	case xml.Directive:
		return p.errorAt("unsupported XML directive")
	default:
		return nil
	}
}

// startElement validates and attaches one layout element.
func (p *layoutParser) startElement(el xml.StartElement) error {
	line := p.lineAt(p.decoder.InputOffset())
	if el.Name.Space != "" {
		return fmt.Errorf("markup: layout: line %d: unknown tag <%s:%s>", line, el.Name.Space, el.Name.Local)
	}

	tag := el.Name.Local
	if !knownLayoutTag(tag) {
		return fmt.Errorf("markup: layout: line %d: unknown tag <%s>", line, tag)
	}

	node, err := parseNodeAttributes(tag, el.Attr)
	if err != nil {
		return fmt.Errorf("markup: layout: line %d: %w", line, err)
	}

	if len(p.stack) == 0 {
		if p.root != nil {
			return fmt.Errorf("markup: layout: line %d: multiple root elements", line)
		}

		p.root = node
	} else {
		parent := p.stack[len(p.stack)-1]
		parent.Children = append(parent.Children, node)
	}

	p.stack = append(p.stack, node)

	return nil
}

// endElement pops the innermost open element.
func (p *layoutParser) endElement() {
	if len(p.stack) > 0 {
		p.stack = p.stack[:len(p.stack)-1]
	}
}

// charData rejects non-whitespace text in a layout document.
func (p *layoutParser) charData(text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}

	return p.errorAt("unexpected text content in layout")
}

// errorAt formats a semantic layout error at the current decoder offset.
func (p *layoutParser) errorAt(message string) error {
	return fmt.Errorf("markup: layout: line %d: %s", p.lineAt(p.decoder.InputOffset()), message)
}

// lineAt returns the 1-based line number at byte offset in the source.
func (p *layoutParser) lineAt(offset int64) int {
	if offset > int64(len(p.src)) {
		offset = int64(len(p.src))
	}

	return strings.Count(p.src[:offset], "\n") + 1
}

// knownLayoutTag reports whether tag is a fixed layout or component tag.
func knownLayoutTag(tag string) bool {
	return layoutTags[tag] || componentTags[tag]
}

// kindForTag returns the node kind for a fixed DSL tag.
func kindForTag(tag string) NodeKind {
	switch {
	case tag == "slot":
		return NodeSlot
	case componentTags[tag]:
		return NodeComponent
	default:
		return NodeRegion
	}
}

// parseNodeAttributes validates and converts one element's static attributes.
func parseNodeAttributes(tag string, attrs []xml.Attr) (*Node, error) {
	node := &Node{Kind: kindForTag(tag), Tag: tag}
	seen := make(map[string]bool, len(attrs))

	for _, attr := range attrs {
		if attr.Name.Space != "" {
			return nil, fmt.Errorf("unknown attribute %q on <%s>", attr.Name.Space+":"+attr.Name.Local, tag)
		}

		name := attr.Name.Local
		if seen[name] {
			return nil, fmt.Errorf("duplicate attribute %q on <%s>", name, tag)
		}

		seen[name] = true

		if err := applyNodeAttribute(node, name, attr.Value); err != nil {
			return nil, err
		}
	}

	if node.Kind == NodeSlot && node.Name == "" {
		return nil, errors.New("<slot> requires a non-empty name attribute")
	}

	return node, nil
}

// applyNodeAttribute sets one validated static attribute on node.
func applyNodeAttribute(node *Node, name, value string) error {
	switch name {
	case "id":
		return setNodeNameValue(&node.ID, "id", value, node.Tag)
	case "name":
		if node.Kind != NodeSlot {
			return fmt.Errorf("unknown attribute %q on <%s>", name, node.Tag)
		}

		return setNodeNameValue(&node.Name, "name", value, node.Tag)
	case "width":
		width, err := parseDimension(value)
		if err != nil {
			return fmt.Errorf("invalid width %q on <%s>: %w", value, node.Tag, err)
		}

		node.Constraints.Width = width

		return nil
	case "height":
		height, err := parseDimension(value)
		if err != nil {
			return fmt.Errorf("invalid height %q on <%s>: %w", value, node.Tag, err)
		}

		node.Constraints.Height = height

		return nil
	case "focus":
		if node.Kind != NodeComponent && node.Kind != NodeSlot {
			return fmt.Errorf("unknown attribute %q on <%s>", name, node.Tag)
		}

		focus, err := parseFocus(value)
		if err != nil {
			return fmt.Errorf("invalid focus %q on <%s>: %w", value, node.Tag, err)
		}

		node.Constraints.Focus = focus

		return nil
	default:
		return fmt.Errorf("unknown attribute %q on <%s>", name, node.Tag)
	}
}

// setNodeNameValue assigns a non-empty string attribute.
func setNodeNameValue(dst *string, attr, value, tag string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("attribute %q on <%s> cannot be empty", attr, tag)
	}

	*dst = value

	return nil
}

// parseDimension parses a positive cell count or the "fill" keyword.
func parseDimension(value string) (Dimension, error) {
	value = strings.TrimSpace(value)
	if strings.EqualFold(value, "fill") {
		return Dimension{Fill: true}, nil
	}

	cells, err := strconv.Atoi(value)
	if err != nil || cells <= 0 {
		return Dimension{}, errors.New(`expected a positive integer or "fill"`)
	}

	return Dimension{Cells: cells}, nil
}

// parseFocus parses a strict boolean focus attribute.
func parseFocus(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, errors.New(`expected "true" or "false"`)
	}
}

// Validate checks the layout tree's fixed tags, nesting rules, unique IDs and
// slot names, component leaf rules, slot names, and dimensions. ParseLayout
// calls it automatically; callers that construct or mutate a Layout can call it
// before rendering.
func (l *Layout) Validate() error {
	if l == nil || l.Root == nil {
		return errors.New("markup: layout: missing <screen> root")
	}

	state := &layoutValidation{
		ids:     make(map[string]bool),
		slots:   make(map[string]bool),
		regions: make(map[string]bool),
	}

	if err := state.node(l.Root, ""); err != nil {
		return fmt.Errorf("markup: layout: %w", err)
	}

	return nil
}

// layoutValidation tracks uniqueness while walking a layout tree.
type layoutValidation struct {
	ids     map[string]bool
	slots   map[string]bool
	regions map[string]bool
}

// node validates one node and recurses into its children.
func (v *layoutValidation) node(n *Node, parentTag string) error {
	if n == nil {
		return errors.New("layout contains a nil node")
	}

	if !knownLayoutTag(n.Tag) {
		return fmt.Errorf("unknown tag <%s>", n.Tag)
	}

	if n.Kind != kindForTag(n.Tag) {
		return fmt.Errorf("tag <%s> has kind %q, want %q", n.Tag, n.Kind, kindForTag(n.Tag))
	}

	if err := v.checkNodeIdentity(n, parentTag); err != nil {
		return err
	}

	if err := validateChildPlacement(parentTag, n.Tag); err != nil {
		return err
	}

	if n.Kind == NodeComponent && len(n.Children) > 0 {
		return fmt.Errorf("<%s> cannot contain child elements", n.Tag)
	}

	for _, child := range n.Children {
		if err := v.node(child, n.Tag); err != nil {
			return err
		}
	}

	return nil
}

// checkNodeIdentity validates uniqueness and per-kind attributes on n.
func (v *layoutValidation) checkNodeIdentity(n *Node, parentTag string) error {
	if err := validateConstraints(n); err != nil {
		return err
	}

	if n.ID != "" {
		if v.ids[n.ID] {
			return fmt.Errorf("duplicate id %q", n.ID)
		}

		v.ids[n.ID] = true
	}

	if n.Kind == NodeSlot {
		if strings.TrimSpace(n.Name) == "" {
			return errors.New("<slot> requires a non-empty name attribute")
		}

		if v.slots[n.Name] {
			return fmt.Errorf("duplicate slot name %q", n.Name)
		}

		v.slots[n.Name] = true
	} else if n.Name != "" {
		return fmt.Errorf("tag <%s> cannot have a slot name", n.Tag)
	}

	if parentTag == "screen" && (n.Tag == "header" || n.Tag == "body" || n.Tag == "footer") {
		if v.regions[n.Tag] {
			return fmt.Errorf("duplicate <%s> region", n.Tag)
		}

		v.regions[n.Tag] = true
	}

	return nil
}

// validateConstraints checks dimension and focus invariants.
func validateConstraints(n *Node) error {
	if err := validateDimension("width", n.Constraints.Width); err != nil {
		return fmt.Errorf("<%s>: %w", n.Tag, err)
	}

	if err := validateDimension("height", n.Constraints.Height); err != nil {
		return fmt.Errorf("<%s>: %w", n.Tag, err)
	}

	if n.Constraints.Focus && n.Kind != NodeComponent && n.Kind != NodeSlot {
		return fmt.Errorf("<%s> cannot be focused; focus applies to components and slots", n.Tag)
	}

	return nil
}

// validateDimension rejects impossible dimension states.
func validateDimension(axis string, d Dimension) error {
	if d.Cells < 0 {
		return fmt.Errorf("invalid %s dimension %d", axis, d.Cells)
	}

	if d.Cells > 0 && d.Fill {
		return fmt.Errorf("invalid %s dimension: cannot be both fixed and fill", axis)
	}

	return nil
}

// validateChildPlacement enforces the fixed layout grammar.
func validateChildPlacement(parentTag, childTag string) error {
	if parentTag == "" {
		if childTag != "screen" {
			return fmt.Errorf("layout root must be <screen>, got <%s>", childTag)
		}

		return nil
	}

	switch parentTag {
	case "screen":
		if childTag == "header" || childTag == "body" || childTag == "footer" {
			return nil
		}

		return fmt.Errorf("<%s> is not allowed directly inside <screen>", childTag)
	case "header", "body", "footer", "row", "col", "slot":
		if childTag == "screen" || childTag == "header" || childTag == "body" || childTag == "footer" {
			return fmt.Errorf("<%s> is not allowed inside <%s>", childTag, parentTag)
		}

		return nil
	default:
		return fmt.Errorf("<%s> cannot contain child elements", parentTag)
	}
}

// Node returns the first node with the given static id, or nil.
func (l *Layout) Node(id string) *Node {
	if l == nil || id == "" {
		return nil
	}

	return findLayoutNode(l.Root, func(n *Node) bool { return n.ID == id })
}

// Slot returns the named slot node, or nil.
func (l *Layout) Slot(name string) *Node {
	if l == nil || name == "" {
		return nil
	}

	return findLayoutNode(l.Root, func(n *Node) bool {
		return n.Kind == NodeSlot && n.Name == name
	})
}

// findLayoutNode performs a depth-first search for the first matching node.
func findLayoutNode(root *Node, match func(*Node) bool) *Node {
	if root == nil {
		return nil
	}

	if match(root) {
		return root
	}

	for _, child := range root.Children {
		if found := findLayoutNode(child, match); found != nil {
			return found
		}
	}

	return nil
}
