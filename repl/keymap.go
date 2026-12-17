package repl

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
)

// KeymapHandler executes one keymap binding. It receives the current session
// context and describes its effect through CommandResult, exactly like a
// colon command handler. Returning an Err surfaces the message in the REPL
// transcript without crashing the UI.
type KeymapHandler func(ctx CommandContext) CommandResult

// KeymapRegistry stores global interactive keybindings by normalized key name.
// Registration is safe for concurrent use by Go providers and the Lua hook
// adapter. Unmatched keys fall through to the component's built-in controls.
type KeymapRegistry struct {
	mu       sync.RWMutex
	bindings map[string]KeymapHandler
}

// NewKeymapRegistry creates an empty keymap registry.
func NewKeymapRegistry() *KeymapRegistry {
	return &KeymapRegistry{bindings: map[string]KeymapHandler{}}
}

// Register binds key to handler. key is a normalized name such as "ctrl-r",
// "ctrl+o", "tab", or a single character. Handler must be non-nil and the key
// must be unique.
func (r *KeymapRegistry) Register(key string, handler KeymapHandler) error {
	name, err := normalizeKeyName(key)
	if err != nil {
		return err
	}

	if handler == nil {
		return fmt.Errorf("repl: keymap %q has nil handler", name)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.bindings == nil {
		r.bindings = map[string]KeymapHandler{}
	}

	if _, exists := r.bindings[name]; exists {
		return fmt.Errorf("repl: duplicate keymap %q", name)
	}

	r.bindings[name] = handler

	return nil
}

// Lookup resolves a key name to its handler.
func (r *KeymapRegistry) Lookup(key string) (KeymapHandler, bool) {
	if r == nil {
		return nil, false
	}

	name, err := normalizeKeyName(key)
	if err != nil {
		return nil, false
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	handler, ok := r.bindings[name]

	return handler, ok
}

// Unregister removes the binding for key and reports whether one existed.
func (r *KeymapRegistry) Unregister(key string) bool {
	if r == nil {
		return false
	}

	name, err := normalizeKeyName(key)
	if err != nil {
		return false
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.bindings[name]; !ok {
		return false
	}

	delete(r.bindings, name)

	return true
}

// Keys returns the registered key names in lexical order.
func (r *KeymapRegistry) Keys() []string {
	if r == nil {
		return nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	keys := make([]string, 0, len(r.bindings))
	for key := range r.bindings {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

// normalizeKeyName lowercases and validates a key name, accepting both
// "ctrl-r" and "ctrl+r" spellings. Key names match Bubble Tea's key vocabulary
// and the names documented for repl.keymap.
func normalizeKeyName(raw string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(raw))
	key = strings.ReplaceAll(key, "+", "-")

	switch key {
	case "escape":
		key = "esc"
	case "return":
		key = "enter"
	case "del":
		key = "delete"
	}

	if _, ok := namedKeys[key]; ok {
		return key, nil
	}

	if strings.HasPrefix(key, "ctrl-") && len(key) == len("ctrl-x") {
		c := key[len("ctrl-")]
		if c >= 'a' && c <= 'z' {
			return key, nil
		}
	}

	if strings.HasPrefix(key, "alt-") {
		rest := key[len("alt-"):]
		if utf8.RuneCountInString(rest) == 1 {
			return key, nil
		}
	}

	if utf8.RuneCountInString(key) == 1 && key != " " {
		return key, nil
	}

	return "", fmt.Errorf("repl: invalid keymap key %q", raw)
}

// namedKeys is the non-character key vocabulary accepted by KeymapRegistry.
var namedKeys = map[string]struct{}{
	"enter":       {},
	"tab":         {},
	"shift-tab":   {},
	"esc":         {},
	"backspace":   {},
	"delete":      {},
	"insert":      {},
	"space":       {},
	"up":          {},
	"down":        {},
	"left":        {},
	"right":       {},
	"home":        {},
	"end":         {},
	"pgup":        {},
	"pgdown":      {},
	"ctrl-up":     {},
	"ctrl-down":   {},
	"ctrl-left":   {},
	"ctrl-right":  {},
	"ctrl-home":   {},
	"ctrl-end":    {},
	"ctrl-pgup":   {},
	"ctrl-pgdown": {},
	"shift-up":    {},
	"shift-down":  {},
	"shift-left":  {},
	"shift-right": {},
	"shift-home":  {},
	"shift-end":   {},
	"f1":          {},
	"f2":          {},
	"f3":          {},
	"f4":          {},
	"f5":          {},
	"f6":          {},
	"f7":          {},
	"f8":          {},
	"f9":          {},
	"f10":         {},
	"f11":         {},
	"f12":         {},
}

// keyTypeNames maps Bubble Tea's non-control key types to canonical keymap
// names. Enter/Tab are listed explicitly because Bubble Tea aliases them to
// control-key values and they must not fall into the control-letter range.
var keyTypeNames = map[tea.KeyType]string{
	tea.KeyEnter:      "enter",
	tea.KeyTab:        "tab",
	tea.KeyShiftTab:   "shift-tab",
	tea.KeyEsc:        "esc",
	tea.KeyBackspace:  "backspace",
	tea.KeyDelete:     "delete",
	tea.KeyInsert:     "insert",
	tea.KeySpace:      "space",
	tea.KeyUp:         "up",
	tea.KeyDown:       "down",
	tea.KeyLeft:       "left",
	tea.KeyRight:      "right",
	tea.KeyHome:       "home",
	tea.KeyEnd:        "end",
	tea.KeyPgUp:       "pgup",
	tea.KeyPgDown:     "pgdown",
	tea.KeyCtrlUp:     "ctrl-up",
	tea.KeyCtrlDown:   "ctrl-down",
	tea.KeyCtrlLeft:   "ctrl-left",
	tea.KeyCtrlRight:  "ctrl-right",
	tea.KeyCtrlHome:   "ctrl-home",
	tea.KeyCtrlEnd:    "ctrl-end",
	tea.KeyCtrlPgUp:   "ctrl-pgup",
	tea.KeyCtrlPgDown: "ctrl-pgdown",
	tea.KeyShiftUp:    "shift-up",
	tea.KeyShiftDown:  "shift-down",
	tea.KeyShiftLeft:  "shift-left",
	tea.KeyShiftRight: "shift-right",
	tea.KeyShiftHome:  "shift-home",
	tea.KeyShiftEnd:   "shift-end",
	tea.KeyF1:         "f1",
	tea.KeyF2:         "f2",
	tea.KeyF3:         "f3",
	tea.KeyF4:         "f4",
	tea.KeyF5:         "f5",
	tea.KeyF6:         "f6",
	tea.KeyF7:         "f7",
	tea.KeyF8:         "f8",
	tea.KeyF9:         "f9",
	tea.KeyF10:        "f10",
	tea.KeyF11:        "f11",
	tea.KeyF12:        "f12",
}

// ctrlKeyNames maps offsets from Bubble Tea's contiguous KeyCtrlA range to
// "ctrl-a".."ctrl-z" without integer-to-byte conversions.
var ctrlKeyNames = [26]string{
	"ctrl-a", "ctrl-b", "ctrl-c", "ctrl-d", "ctrl-e", "ctrl-f", "ctrl-g",
	"ctrl-h", "ctrl-i", "ctrl-j", "ctrl-k", "ctrl-l", "ctrl-m", "ctrl-n",
	"ctrl-o", "ctrl-p", "ctrl-q", "ctrl-r", "ctrl-s", "ctrl-t", "ctrl-u",
	"ctrl-v", "ctrl-w", "ctrl-x", "ctrl-y", "ctrl-z",
}

// keyNameForMsg maps a Bubble Tea key message to its canonical keymap name. It
// returns "" when the message carries no key.
func keyNameForMsg(msg tea.KeyMsg) string {
	if name, ok := keyTypeNames[msg.Type]; ok {
		return name
	}

	if msg.Type == tea.KeyRunes {
		if len(msg.Runes) != 1 {
			return ""
		}

		r := strings.ToLower(string(msg.Runes[0]))
		if msg.Alt {
			return "alt-" + r
		}

		return r
	}

	if offset := int(msg.Type - tea.KeyCtrlA); offset >= 0 && offset < len(ctrlKeyNames) {
		return ctrlKeyNames[offset]
	}

	return ""
}
