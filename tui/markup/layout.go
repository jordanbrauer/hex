package markup

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"sort"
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
	// NodePopup is a fixed post-flow overlay node placed relative to a flow
	// component id.
	NodePopup NodeKind = "popup"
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

// PopupSpec holds the static overlay attributes of a popup node. Anchor and
// Placement are required; Align defaults to "start" and Border defaults to
// "none".
type PopupSpec struct {
	// Anchor is the id of the flow component the popup is placed against.
	Anchor string
	// Placement is "above" or "below" the anchor component.
	Placement string
	// Align is "start", "center", or "end" relative to the anchor width.
	Align string
	// MaxHeight limits the popup's outer height in cells, including border.
	MaxHeight int
	// Border is "none", "single", "rounded", or "double".
	Border string
}

// Node is one element of a slot-based layout tree. Tag is the fixed DSL tag
// name; ID, Name, Constraints, Popup, and Children carry its static attributes
// and nested slots/components.
type Node struct {
	// Kind classifies the node as region, slot, component, or popup.
	Kind NodeKind
	// Tag is the fixed DSL tag name, e.g. "screen" or "console".
	Tag string
	// ID is the optional unique identifier from the id attribute.
	ID string
	// Name is the slot name for slot nodes; empty for other kinds.
	Name string
	// Constraints holds the static width/height/focus attributes.
	Constraints Constraints
	// Popup holds overlay attributes for popup nodes; nil for other kinds.
	Popup *PopupSpec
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
		"popup":  true,
	}
	componentTags = map[string]bool{
		"console":  true,
		"hud":      true,
		"keyhints": true,
		"panel":    true,
	}
)

// ParseLayout parses and validates a slot-based XML layout document. It accepts
// only the fixed layout tags (screen, header, body, footer, row, col, slot,
// popup) and fixed component tags (console, hud, keyhints, panel) with static
// attributes, and returns clear errors for unknown tags/attributes or malformed
// layouts.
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
	case tag == "popup":
		return NodePopup
	case componentTags[tag]:
		return NodeComponent
	default:
		return NodeRegion
	}
}

// parseNodeAttributes validates and converts one element's static attributes.
func parseNodeAttributes(tag string, attrs []xml.Attr) (*Node, error) {
	node := &Node{Kind: kindForTag(tag), Tag: tag}
	if node.Kind == NodePopup {
		node.Popup = &PopupSpec{Align: "start", Border: "none"}
	}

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

	if node.Kind == NodePopup {
		if err := validatePopupSpec(node); err != nil {
			return nil, err
		}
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
	}

	if !isPopupAttribute(name) {
		return fmt.Errorf("unknown attribute %q on <%s>", name, node.Tag)
	}

	if node.Kind != NodePopup {
		return fmt.Errorf("unknown attribute %q on <%s>", name, node.Tag)
	}

	return applyPopupAttribute(node, name, value)
}

// isPopupAttribute reports whether name is a popup-only attribute.
func isPopupAttribute(name string) bool {
	switch name {
	case "anchor", "placement", "align", "max-height", "border":
		return true
	default:
		return false
	}
}

// applyPopupAttribute sets one validated popup-only attribute on node.
func applyPopupAttribute(node *Node, name, value string) error {
	switch name {
	case "anchor":
		return setNodeNameValue(&node.Popup.Anchor, name, value, node.Tag)
	case "placement":
		placement, err := parsePopupPlacement(value)
		if err != nil {
			return fmt.Errorf("invalid placement %q on <%s>: %w", value, node.Tag, err)
		}

		node.Popup.Placement = placement

		return nil
	case "align":
		align, err := parsePopupAlign(value)
		if err != nil {
			return fmt.Errorf("invalid align %q on <%s>: %w", value, node.Tag, err)
		}

		node.Popup.Align = align

		return nil
	case "max-height":
		maxHeight, err := parseMaxHeight(value)
		if err != nil {
			return fmt.Errorf("invalid max-height %q on <%s>: %w", value, node.Tag, err)
		}

		node.Popup.MaxHeight = maxHeight

		return nil
	case "border":
		border, err := parsePopupBorder(value)
		if err != nil {
			return fmt.Errorf("invalid border %q on <%s>: %w", value, node.Tag, err)
		}

		node.Popup.Border = border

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

// parsePopupPlacement parses a strict popup placement keyword.
func parsePopupPlacement(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "above", "below":
		return value, nil
	default:
		return "", errors.New(`expected "above" or "below"`)
	}
}

// parsePopupAlign parses a strict popup alignment keyword.
func parsePopupAlign(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "start", "center", "end":
		return value, nil
	default:
		return "", errors.New(`expected "start", "center", or "end"`)
	}
}

// parsePopupBorder parses a strict popup border style keyword.
func parsePopupBorder(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "none", "single", "rounded", "double":
		return value, nil
	default:
		return "", errors.New(`expected "none", "single", "rounded", or "double"`)
	}
}

// parseMaxHeight parses a positive integer cell height cap.
func parseMaxHeight(value string) (int, error) {
	cells, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || cells <= 0 {
		return 0, errors.New("expected a positive integer")
	}

	return cells, nil
}

// validatePopupSpec checks required and enumerated popup attributes.
func validatePopupSpec(n *Node) error {
	if n == nil || n.Popup == nil {
		return errors.New("<popup> requires popup attributes")
	}

	if strings.TrimSpace(n.ID) == "" {
		return errors.New("<popup> requires a non-empty id attribute")
	}

	if strings.TrimSpace(n.Popup.Anchor) == "" {
		return errors.New(`<popup> requires an "anchor" attribute`)
	}

	if n.Popup.Placement == "" {
		return errors.New(`<popup> requires a "placement" attribute`)
	}

	if validationErr := validatePopupValues(n.Popup); validationErr != nil {
		return validationErr
	}

	return nil
}

// validatePopupValues checks optional popup fields against their allowed
// values after defaults are applied.
func validatePopupValues(spec *PopupSpec) error {
	switch spec.Placement {
	case "above", "below":
	default:
		return fmt.Errorf("invalid placement %q on <popup>: expected \"above\" or \"below\"", spec.Placement)
	}

	switch spec.Align {
	case "", "start", "center", "end":
	default:
		return fmt.Errorf("invalid align %q on <popup>: expected \"start\", \"center\", or \"end\"", spec.Align)
	}

	switch spec.Border {
	case "", "none", "single", "rounded", "double":
	default:
		return fmt.Errorf("invalid border %q on <popup>: expected \"none\", \"single\", \"rounded\", or \"double\"", spec.Border)
	}

	if spec.MaxHeight < 0 {
		return fmt.Errorf("invalid max-height %d on <popup>: expected a positive integer", spec.MaxHeight)
	}

	return nil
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
		ids:          make(map[string]bool),
		slots:        make(map[string]bool),
		regions:      make(map[string]bool),
		components:   make(map[string]bool),
		popupAnchors: make(map[string]string),
	}

	if err := state.node(l.Root, "", false); err != nil {
		return fmt.Errorf("markup: layout: %w", err)
	}

	if err := state.validatePopupAnchors(); err != nil {
		return fmt.Errorf("markup: layout: %w", err)
	}

	return nil
}

// layoutValidation tracks uniqueness while walking a layout tree.
type layoutValidation struct {
	ids          map[string]bool
	slots        map[string]bool
	regions      map[string]bool
	components   map[string]bool
	popupAnchors map[string]string
}

// node validates one node and recurses into its children.
func (v *layoutValidation) node(n *Node, parentTag string, inPopup bool) error {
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

	if n.Kind == NodeComponent && !inPopup && n.ID != "" {
		v.components[n.ID] = true
	}

	if n.Kind == NodePopup {
		if err := validatePopupSpec(n); err != nil {
			return err
		}

		v.popupAnchors[n.ID] = n.Popup.Anchor
	}

	childInPopup := inPopup || n.Kind == NodePopup
	for _, child := range n.Children {
		if err := v.node(child, n.Tag, childInPopup); err != nil {
			return err
		}
	}

	return nil
}

// validatePopupAnchors verifies every popup points at a flow component id.
func (v *layoutValidation) validatePopupAnchors() error {
	for _, id := range v.popupOrder() {
		anchor := v.popupAnchors[id]
		if v.components[anchor] {
			continue
		}

		if v.ids[anchor] {
			return fmt.Errorf("popup %q anchor %q is not a flow component", id, anchor)
		}

		return fmt.Errorf("popup %q anchor %q does not match any flow component", id, anchor)
	}

	return nil
}

// popupOrder returns popup ids in deterministic sorted order for validation.
func (v *layoutValidation) popupOrder() []string {
	ids := make([]string, 0, len(v.popupAnchors))
	for id := range v.popupAnchors {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	return ids
}

// checkNodeIdentity validates uniqueness and per-kind attributes on n.
func (v *layoutValidation) checkNodeIdentity(n *Node, parentTag string) error {
	if err := validateConstraints(n); err != nil {
		return err
	}

	if n.Kind == NodePopup {
		if err := validatePopupSpecValues(n); err != nil {
			return err
		}

		if n.ID == "" {
			return errors.New("<popup> requires a non-empty id attribute")
		}
	} else if n.Popup != nil {
		return fmt.Errorf("tag <%s> cannot have popup attributes", n.Tag)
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

// validatePopupSpecValues validates constructed popup nodes that bypass parse.
func validatePopupSpecValues(n *Node) error {
	if n.Popup == nil {
		return errors.New("<popup> requires popup attributes")
	}

	if strings.TrimSpace(n.Popup.Anchor) == "" {
		return errors.New(`<popup> requires an "anchor" attribute`)
	}

	if n.Popup.Placement == "" {
		return errors.New(`<popup> requires a "placement" attribute`)
	}

	return validatePopupValues(n.Popup)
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
		if childTag == "header" || childTag == "body" || childTag == "footer" || childTag == "popup" {
			return nil
		}

		return fmt.Errorf("<%s> is not allowed directly inside <screen>", childTag)
	case "header", "body", "footer", "row", "col", "slot", "popup":
		if childTag == "screen" || childTag == "header" || childTag == "body" || childTag == "footer" {
			return fmt.Errorf("<%s> is not allowed inside <%s>", childTag, parentTag)
		}

		if childTag == "popup" {
			return fmt.Errorf("<popup> is not allowed inside <%s>", parentTag)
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
