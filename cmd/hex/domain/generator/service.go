package generator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	hexerrors "github.com/jordanbrauer/hex/errors"
)

// funcMap is available inside every template a Blueprint renders.
var funcMap = template.FuncMap{
	"lower":      strings.ToLower,
	"upper":      strings.ToUpper,
	"title":      TitleCase,
	"pascal":     PascalCase,
	"camel":      CamelCase,
	"snake":      SnakeCase,
	"pluralise":  Pluralise,
	"pluralize":  Pluralise, // alias for US spelling
	"go_package": GoPackageName,
}

// Options configures how Service applies a Blueprint.
type Options struct {
	// DryRun records what would be written but does not touch disk.
	DryRun bool
	// Force overwrites existing files. Without it, an existing target
	// is skipped (DryRun) or refused (real run).
	Force bool
}

// Service applies Blueprints — rendering their Files and wiring their
// Wires — against a target project root. It holds no per-invocation
// state; every call takes the Options it needs and returns the actions
// it took (or, under DryRun, would take).
type Service struct {
	repo Repository
}

// NewService wires the Repository into a Service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Run looks up the named blueprint and applies it. See Apply.
func (s *Service) Run(ctx context.Context, blueprintID, root string, data any, opts Options) ([]Action, error) {
	bp, err := s.repo.Get(ctx, blueprintID)
	if err != nil {
		return nil, err
	}

	return s.Apply(ctx, bp, root, data, opts)
}

// Apply renders bp's Files and applies its Wires against root, evaluating
// every template string (Target, File, Marker, Insertion) against data.
// Commands that need conditional files/wires beyond a static Blueprint
// (make controller's route wiring, make command's group logic) call
// RenderFile/WireMarker/WireImport/PromoteImport directly instead.
func (s *Service) Apply(ctx context.Context, bp *Blueprint, root string, data any, opts Options) ([]Action, error) {
	var actions []Action

	for _, f := range bp.Files {
		target, err := renderString(f.Target, data)
		if err != nil {
			return actions, fmt.Errorf("render target for %s: %w", f.Template, err)
		}

		act, err := s.RenderFile(ctx, f.Template, filepath.Join(root, target), data, opts)
		if err != nil {
			return actions, err
		}

		actions = append(actions, act)
	}

	for _, w := range bp.Wires {
		file, err := renderString(w.File, data)
		if err != nil {
			return actions, err
		}

		insertion, err := renderString(w.Insertion, data)
		if err != nil {
			return actions, err
		}

		detail, err := renderString(w.Detail, data)
		if err != nil {
			return actions, err
		}

		act, err := s.WireMarker(filepath.Join(root, file), w.Marker, insertion, detail, opts)
		if err != nil {
			return actions, err
		}

		if act != nil {
			actions = append(actions, *act)
		}
	}

	return actions, nil
}

// renderString evaluates a Go template string against data, used for
// Blueprint Target/File/Marker/Insertion fields.
func renderString(text string, data any) (string, error) {
	tpl, err := template.New("").Funcs(funcMap).Parse(text)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// RenderFile loads templatePath from the Repository, executes it with
// data, and writes the result to target with the default scaffold mode (0644).
func (s *Service) RenderFile(ctx context.Context, templatePath, target string, data any, opts Options) (Action, error) {
	return s.RenderFileMode(ctx, templatePath, target, data, 0o644, opts)
}

// RenderFileMode is RenderFile with an explicit file mode. Generators use it
// for scaffolded assets whose permissions are part of their contract (for
// example an htpasswd file that must be 0600). Existing files are still
// refused unless opts.Force is set and dry-run reports the projected action
// without touching disk.
func (s *Service) RenderFileMode(
	ctx context.Context,
	templatePath, target string,
	data any,
	mode fs.FileMode,
	opts Options,
) (Action, error) {
	content, err := s.renderTemplate(ctx, templatePath, data)
	if err != nil {
		return Action{}, err
	}

	return writeFileMode(target, content, mode, opts)
}

// RenderTemplate executes templatePath with data and returns the rendered
// bytes without touching disk. Go targets are gofmt-formatted, matching
// RenderFile. Pair it with WireMarkerSource to validate wiring against content
// a dry run projected but did not write.
func (s *Service) RenderTemplate(ctx context.Context, templatePath, target string, data any) ([]byte, error) {
	content, err := s.renderTemplate(ctx, templatePath, data)
	if err != nil {
		return nil, err
	}

	if strings.HasSuffix(target, ".go") {
		formatted, ferr := format.Source(content)
		if ferr != nil {
			return nil, fmt.Errorf("format %s: %w", target, ferr)
		}

		content = formatted
	}

	return content, nil
}

// renderTemplate loads templatePath, executes it with data, and returns the
// raw rendered bytes.
func (s *Service) renderTemplate(ctx context.Context, templatePath string, data any) ([]byte, error) {
	source, err := s.repo.Read(ctx, templatePath)
	if err != nil {
		return nil, fmt.Errorf("read template %s: %w", templatePath, err)
	}

	tpl, err := template.New(filepath.Base(templatePath)).Funcs(funcMap).Parse(string(source))
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", templatePath, err)
	}

	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("execute template %s: %w", templatePath, err)
	}

	return buf.Bytes(), nil
}

// WriteRaw persists content to target verbatim (no template rendering).
// Used to publish framework-shipped config files unchanged.
func (s *Service) WriteRaw(target string, content []byte, opts Options) (Action, error) {
	return writeFile(target, content, opts)
}

// Copy writes the repository template at templatePath to target verbatim. It
// is the scaffold-asset path: a file that is itself a template for another
// engine — a site theme's html/template pages, say — must not be parsed as a
// generator template, or its actions would be evaluated against the
// generator's data. The usual refusal, force and dry-run semantics apply.
func (s *Service) Copy(ctx context.Context, templatePath, target string, opts Options) (Action, error) {
	data, err := s.repo.Read(ctx, templatePath)
	if err != nil {
		return Action{}, fmt.Errorf("read template %s: %w", templatePath, err)
	}

	return writeFile(target, data, opts)
}

// Publish copies srcPath from srcFS to target verbatim.
func (s *Service) Publish(srcFS fs.FS, srcPath, target string, opts Options) (Action, error) {
	data, err := fs.ReadFile(srcFS, srcPath)
	if err != nil {
		return Action{}, fmt.Errorf("publish read %s: %w", srcPath, err)
	}

	return writeFile(target, data, opts)
}

// PublishAll copies every file whose name matches suffix from srcFS's
// root into targetDir.
func (s *Service) PublishAll(srcFS fs.FS, suffix, targetDir string, opts Options) ([]Action, error) {
	entries, err := fs.ReadDir(srcFS, ".")
	if err != nil {
		return nil, fmt.Errorf("publishAll read dir: %w", err)
	}

	var actions []Action

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if suffix != "" && !strings.HasSuffix(entry.Name(), suffix) {
			continue
		}

		target := filepath.Join(targetDir, entry.Name())

		act, err := s.Publish(srcFS, entry.Name(), target, opts)
		if err != nil {
			return actions, err
		}

		actions = append(actions, act)
	}

	return actions, nil
}

// writeFile persists content to target unless opts.DryRun is set.
// Missing parent directories are created. Existing files are refused
// unless opts.Force is set. A .go target is run through go/format first:
// generators emit Go, so a scaffold must never fail its own fmt-check
// because a template carried a stray blank line or an unsorted import
// group — and a template that does not parse is rejected before it lands.
func writeFile(target string, content []byte, opts Options) (Action, error) {
	return writeFileMode(target, content, 0o644, opts)
}

// writeFileMode is the shared write path for RenderFile and WriteRaw. Go
// targets are gofmt-formatted before they land; mode is applied on create
// (0 defaults to 0644). Existing files are refused unless opts.Force is set.
func writeFileMode(target string, content []byte, mode fs.FileMode, opts Options) (Action, error) {
	if strings.HasSuffix(target, ".go") {
		formatted, err := format.Source(content)
		if err != nil {
			return Action{}, fmt.Errorf("format %s: %w", target, err)
		}

		content = formatted
	}

	if mode == 0 {
		mode = 0o644
	}

	_, statErr := os.Stat(target)
	exists := statErr == nil

	if opts.DryRun {
		switch {
		case exists && !opts.Force:
			return Action{Kind: "skip", Path: target, Detail: "exists; use --force"}, nil
		case exists:
			return Action{Kind: "overwrite", Path: target}, nil
		default:
			return Action{Kind: "create", Path: target}, nil
		}
	}

	if exists && !opts.Force {
		return Action{}, hexerrors.Wrap(nil, ErrTargetExists, "refusing to overwrite %s (use --force)", target)
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { //nolint:gosec // G301: scaffolded project directories are shared; 0755 is the intended mode
		return Action{}, fmt.Errorf("mkdir %s: %w", filepath.Dir(target), err)
	}

	if err := os.WriteFile(target, content, mode); err != nil { //nolint:gosec // G306: mode is chosen by the generator contract (0644 sources, 0600 secrets)
		return Action{}, fmt.Errorf("write %s: %w", target, err)
	}

	if exists {
		return Action{Kind: "overwrite", Path: target}, nil
	}

	return Action{Kind: "create", Path: target}, nil
}

// Mkdirp creates dir (and parents) unless it already exists. Returns nil
// when dir already exists — a silent no-op, nothing to record.
func (s *Service) Mkdirp(dir string, opts Options) (*Action, error) {
	if _, err := os.Stat(dir); err == nil {
		return nil, nil
	}

	if opts.DryRun {
		return &Action{Kind: "mkdir", Path: dir}, nil
	}

	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: scaffolded project directories are shared; 0755 is the intended mode
		return nil, fmt.Errorf("mkdir %s: %w", dir, err)
	}

	return &Action{Kind: "mkdir", Path: dir}, nil
}

// WireMarker inserts insertion above marker in path, recording detail
// (e.g. "added Payments") against the resulting action. Idempotent: if
// insertion (trimmed) already appears in path, it records a "skip"
// action instead of inserting again. Under opts.DryRun it validates
// read-only that the marker exists and does not touch disk.
//
// A .go target is gofmt-formatted after insertion when the result parses, so
// wired fields and registrations land aligned instead of leaving the project's
// fmt-check dirty.
func (s *Service) WireMarker(path, marker, insertion, detail string, opts Options) (*Action, error) {
	return s.wireAbove(path, marker, insertion, detail, "marker", opts)
}

// WireBefore inserts insertion above the bare code line anchor in path, the
// same way WireMarker inserts above a marker comment. Use it for registrations
// whose order is a hard requirement rather than a generator convention: a
// provider resolved by another provider during Register must appear before it,
// and the // hex:providers marker sits at the end of the list. The anchor must
// be the first non-whitespace token on its line (e.g. "provider.Web(),").
// Idempotent: an insertion that already appears records a "skip". Under
// opts.DryRun it validates read-only that the anchor exists.
func (s *Service) WireBefore(path, anchor, insertion, detail string, opts Options) (*Action, error) {
	return s.wireAbove(path, anchor, insertion, detail, "anchor", opts)
}

// WireMarkerSource inserts insertion above marker in source the same way
// WireMarker does for a file on disk, recording detail against the resulting
// action. Use it for projected content rendered in memory — a dry run's
// not-yet-written file — so wiring validates the marker against that content
// instead of failing to read a missing path. Under opts.DryRun it writes
// nothing; otherwise the wired source is written to path.
func (s *Service) WireMarkerSource(path string, source []byte, marker, insertion, detail string, opts Options) (*Action, error) {
	return s.wireSourceAbove(path, source, marker, insertion, detail, "marker", opts)
}

// wireAbove is the shared implementation of WireMarker and WireBefore; kind
// names the bare line the insertion goes above in error messages.
func (s *Service) wireAbove(path, marker, insertion, detail, kind string, opts Options) (*Action, error) {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is a trusted generator blueprint under the project root
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	return s.wireSourceAbove(path, source, marker, insertion, detail, kind, opts)
}

// wireSourceAbove applies marker/anchor insertion to source and records the
// action, writing the result to path unless opts.DryRun is set.
func (s *Service) wireSourceAbove(path string, source []byte, marker, insertion, detail, kind string, opts Options) (*Action, error) {
	wired, changed, err := insertAboveLine(source, marker, insertion, kind)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if changed && strings.HasSuffix(path, ".go") {
		// Best effort: a file the generator cannot parse is left as wired,
		// which is what PreflightWire exists to catch before any write.
		if formatted, ferr := format.Source(wired); ferr == nil {
			wired = formatted
		}
	}

	if opts.DryRun {
		return markerAction(path, detail, changed), nil
	}

	if changed {
		if err := os.WriteFile(path, wired, 0o644); err != nil { //nolint:gosec // G306: scaffolded sources are user-editable; 0644 is the intended mode
			return nil, fmt.Errorf("write %s: %w", path, err)
		}
	}

	return markerAction(path, detail, changed), nil
}

// markerAction records a marker wiring: "skip" when the insertion is already
// there, "wire" when it was (or, under DryRun, would be) inserted.
func markerAction(path, detail string, changed bool) *Action {
	if !changed {
		return &Action{Kind: "skip", Path: path, Detail: "already wired"}
	}

	return &Action{Kind: "wire", Path: path, Detail: detail}
}

// WireImport adds importPath to path's import block if not already
// present. Returns a nil Action when the import already exists — a
// silent, idempotent no-op.
func (s *Service) WireImport(path, importPath string, opts Options) (*Action, error) {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is a trusted generator blueprint under the project root
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	if bytes.Contains(source, []byte(`"`+importPath+`"`)) {
		return nil, nil // already imported
	}

	if opts.DryRun {
		return &Action{Kind: "wire", Path: path, Detail: "import " + importPath}, nil
	}

	if err := addImport(path, importPath); err != nil {
		return nil, err
	}

	return &Action{Kind: "wire", Path: path, Detail: "import " + importPath}, nil
}

// WireImportAlias adds importPath to path's import block as
// `alias "importPath"` when it is not already imported. The alias matters
// when the imported package's name collides with one the file already uses
// (two provider packages, say), so the generated registration compiles
// without the developer hand-editing the import block. Returns a nil Action
// when the import already exists.
func (s *Service) WireImportAlias(path, alias, importPath string, opts Options) (*Action, error) {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is a trusted generator blueprint under the project root
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	if bytes.Contains(source, []byte(`"`+importPath+`"`)) {
		return nil, nil // already imported, aliased or not
	}

	detail := "import " + alias + " " + importPath

	if opts.DryRun {
		return &Action{Kind: "wire", Path: path, Detail: detail}, nil
	}

	if err := insertImportLine(path, alias+" "+fmt.Sprintf("%q", importPath), `"`+importPath+`"`); err != nil {
		return nil, err
	}

	return &Action{Kind: "wire", Path: path, Detail: detail}, nil
}

// PreflightWire reports whether wiring insertion above marker in path — first
// adding `alias "importPath"` to the import block when importPath is set and
// not already imported, the exact sequence WireImportAlias then WireMarker
// writes — would leave path parsing as Go. Nothing is written: the wiring runs
// on an in-memory copy and the result must parse. It checks shape, not types:
// an identifier the wired file never imports is a compile error the parse
// cannot see.
//
// Generators that write files before wiring a pre-existing one call this first,
// so an unwireable target is rejected before any file lands (a partial scaffold
// is worse than no scaffold). A single-line import (`import "x"`, with no
// block) and a marker at file scope both fail: the import has nowhere to go and
// the registration cannot stand outside a declaration. Pass an empty importPath
// to preflight marker wiring alone.
func (s *Service) PreflightWire(path, marker, alias, importPath, insertion string) error {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is a trusted generator blueprint under the project root
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	wired, err := wireSource(source, marker, alias, importPath, insertion)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	if _, err := format.Source(wired); err != nil {
		return fmt.Errorf("%s: inserting %s above %s would not parse: %w", path, insertion, marker, err)
	}

	return nil
}

// wireSource applies the aliased-import then marker-insertion transformations
// to source in memory, returning what those two wirings would write.
func wireSource(source []byte, marker, alias, importPath, insertion string) ([]byte, error) {
	src := source

	if importPath != "" {
		spec := fmt.Sprintf("%q", importPath)
		if alias != "" {
			spec = alias + " " + spec
		}

		wired, _, err := addImportToSource(src, spec, `"`+importPath+`"`)
		if err != nil {
			return nil, err
		}

		src = wired
	}

	wired, _, err := addInsertionToSource(src, marker, insertion)

	return wired, err
}

// PromoteImport rewrites a blank import (`_ "x"`) in file to a real one.
// Returns a nil Action when there was nothing to promote.
func (s *Service) PromoteImport(file, importPath string, opts Options) (*Action, error) {
	data, err := os.ReadFile(file) //nolint:gosec // G304: path is a trusted generator blueprint under the project root
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	if !bytes.Contains(data, []byte(fmt.Sprintf(`_ %q`, importPath))) {
		return nil, nil // already promoted or never blank
	}

	if opts.DryRun {
		return &Action{Kind: "wire", Path: file, Detail: "promote import " + importPath}, nil
	}

	if err := promoteBlankImport(file, importPath); err != nil {
		return nil, err
	}

	return &Action{Kind: "wire", Path: file, Detail: "promote import " + importPath}, nil
}

// Report writes actions to w: one JSON object when output is "json",
// otherwise one human-readable line per action.
func Report(w io.Writer, actions []Action, dryRun bool, output string) error {
	if output == "json" {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")

		return enc.Encode(struct {
			DryRun  bool     `json:"dry_run"`
			Actions []Action `json:"actions"`
		}{DryRun: dryRun, Actions: actions})
	}

	for _, a := range actions {
		if err := printAction(w, a, dryRun); err != nil {
			return err
		}
	}

	return nil
}

// printAction renders one action as a human-readable line.
func printAction(w io.Writer, a Action, dryRun bool) error {
	label := a.Path

	switch a.Kind {
	case "wire", "skip":
		if a.Detail != "" {
			label = fmt.Sprintf("%s (%s)", a.Path, a.Detail)
		}
	case "mkdir":
		label = a.Path + string(os.PathSeparator)
	}

	if dryRun {
		_, err := fmt.Fprintf(w, "would %s %s\n", a.Kind, label)

		return err
	}

	if a.Kind == "skip" {
		_, err := fmt.Fprintln(w, "•", label)

		return err
	}

	_, err := fmt.Fprintln(w, "→", label)

	return err
}

// markerLineIndex finds the first line that is only marker once surrounding
// whitespace is trimmed, returning its index. Returns -1 when absent. The
// whole-line requirement prevents a prose mention of the marker (a doc
// comment, say) from being mistaken for an insertion point; the returned
// indent is the line's leading whitespace.
func markerLineIndex(lines []string, marker string) (int, string) {
	for i, line := range lines {
		if strings.TrimSpace(line) != marker {
			continue
		}

		trimmed := strings.TrimLeft(line, " \t")

		return i, line[:len(line)-len(trimmed)]
	}

	return -1, ""
}

// addInsertionToSource inserts insertion on a new line above marker in source,
// keeping the marker line's indentation. changed is false when the exact text
// is already present — an idempotent no-op that leaves source untouched.
func addInsertionToSource(source []byte, marker, insertion string) (out []byte, changed bool, err error) {
	return insertAboveLine(source, marker, insertion, "marker")
}

// insertAboveLine inserts insertion above the first bare line equal to marker.
// kind names the marker in the not-found error ("marker" for a marker comment,
// "anchor" for a code line).
func insertAboveLine(source []byte, marker, insertion, kind string) (out []byte, changed bool, err error) {
	if containsInsertion(source, bytes.TrimSpace([]byte(insertion))) {
		return source, false, nil
	}

	lines := strings.Split(string(source), "\n")

	markerLine, indent := markerLineIndex(lines, marker)
	if markerLine < 0 {
		return nil, false, fmt.Errorf("%s %q not found as a bare line", kind, marker)
	}

	block := indent + strings.TrimLeft(insertion, "\r\n\t ")

	wired := append([]string{}, lines[:markerLine]...)
	wired = append(wired, block)
	wired = append(wired, lines[markerLine:]...)

	return []byte(strings.Join(wired, "\n")), true, nil
}

// containsInsertion reports whether source already carries insertion. It falls
// back to a whitespace-insensitive comparison because a wired .go target is
// gofmt-formatted, and gofmt re-aligns a struct literal's values when another
// field is longer — the raw text is then not a stable identity for an inserted
// field.
func containsInsertion(source, insertion []byte) bool {
	if bytes.Contains(source, insertion) {
		return true
	}

	return strings.Contains(squeezeSpace(string(source)), squeezeSpace(string(insertion)))
}

// squeezeSpace collapses every whitespace run to one space, so two differently
// formatted stretches of source compare equal.
func squeezeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// addImport inserts importPath into path's import block if not already
// present. Simple heuristic: locate the first `import (` line and the
// next `)`; insert a tab-indented line above the closing paren. The file is
// then gofmt-formatted so the import stays sorted.
func addImport(path, importPath string) error {
	return insertImportLine(path, fmt.Sprintf("%q", importPath), `"`+importPath+`"`)
}

// insertImportLine inserts spec (an import spec such as `"path"` or
// `alias "path"`) above the closing paren of path's first import block,
// then rewrites the file gofmt-formatted. present is the substring whose
// presence means the import is already there.
func insertImportLine(path, spec, present string) error {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is a trusted generator blueprint under the project root
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	wired, changed, err := addImportToSource(source, spec, present)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	if !changed {
		return nil // already imported
	}

	return os.WriteFile(path, wired, 0o644) //nolint:gosec // G306: scaffolded sources are user-editable; 0644 is the intended mode
}

// addImportToSource inserts spec above the closing paren of source's first
// import block and gofmt-formats the result, so the wired import lands in
// sorted position instead of at the end of the block. present is the substring
// whose presence means the import is already there, in which case source comes
// back unchanged with changed=false. A file with a single-line import has no
// block to insert into and errors.
func addImportToSource(source []byte, spec, present string) (out []byte, changed bool, err error) {
	src := string(source)

	if strings.Contains(src, present) {
		return source, false, nil
	}

	openIdx := strings.Index(src, "import (")
	if openIdx < 0 {
		return nil, false, errors.New("import block not found")
	}

	closeIdx := strings.Index(src[openIdx:], ")")
	if closeIdx < 0 {
		return nil, false, errors.New("import block not closed")
	}

	closeIdx += openIdx

	lineStart := strings.LastIndex(src[:closeIdx], "\n")
	if lineStart < 0 {
		lineStart = openIdx
	} else {
		lineStart++
	}

	inserted := src[:lineStart] + "\t" + spec + "\n" + src[lineStart:]

	formatted, err := format.Source([]byte(inserted))
	if err != nil {
		return nil, false, fmt.Errorf("format after import wiring: %w", err)
	}

	return formatted, true, nil
}

// promoteBlankImport rewrites the underscore-blank form of an import into
// a normal import so name references compile. Idempotent.
func promoteBlankImport(file, importPath string) error {
	data, err := os.ReadFile(file) //nolint:gosec // G304: path is a trusted generator blueprint under the project root
	if err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}

	blank := fmt.Sprintf(`_ %q`, importPath)
	promoted := fmt.Sprintf(`%q`, importPath)

	if !bytes.Contains(data, []byte(blank)) {
		return nil // already promoted or never blank
	}

	out := bytes.ReplaceAll(data, []byte(blank), []byte(promoted))

	return os.WriteFile(file, out, 0o644) //nolint:gosec // G306: scaffolded sources are user-editable; 0644 is the intended mode
}
