package model

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
	hexerrors "github.com/jordanbrauer/hex/errors"
)

const (
	providersMarker    = "// hex:providers"
	modelsMarker       = "// hex:models"
	providerModelsWire = "provider.Models(),"
)

// preflight proves a run will not clobber existing targets or leave a partial
// scaffold when marker wiring cannot parse. Nothing is written here.
func preflight(svc *generator.Service, root string, data modelData, opts generator.Options) error {
	targets := generatedTargets(root, data)
	seenTargets := make(map[string]bool, len(targets))
	for _, target := range targets {
		if seenTargets[target] {
			return fmt.Errorf("generated target collision: %s", target)
		}

		seenTargets[target] = true
	}

	if !opts.DryRun && !opts.Force {
		for _, target := range targets {
			if _, err := os.Stat(target); err == nil {
				return hexerrors.Wrap(nil, generator.ErrTargetExists, "refusing to overwrite %s (use --force)", target)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("stat %s: %w", target, err)
			}
		}
	}

	bootFile := filepath.Join(root, "app", "boot.go")
	if hasMarker(bootFile, providersMarker) {
		if err := svc.PreflightWire(bootFile, providersMarker, "", "", providerModelsWire); err != nil {
			return fmt.Errorf("%w; no files were written. Register provider.Models() above %s by hand", err, providersMarker)
		}
	}

	modelsFile := filepath.Join(root, "app", "provider", "models.go")
	if hasMarker(modelsFile, modelsMarker) {
		insertion := data.ModelDefine + ","
		if err := svc.PreflightWire(modelsFile, modelsMarker, data.DomainImportAlias, data.DomainImportPath, insertion); err != nil {
			return fmt.Errorf("%w; no files were written. Add %s above %s in app/provider/models.go by hand", err, data.ModelDefine, modelsMarker)
		}
	}

	return nil
}

// generatedTargets lists every file a model run renders from templates.
func generatedTargets(root string, data modelData) []string {
	targets := []string{
		domainTarget(root, data, data.Package+".go"),
		domainTarget(root, data, "repository.go"),
	}

	if data.HasMigration {
		targets = append(targets,
			migrationTarget(root, data, "up"),
			migrationTarget(root, data, "down"),
		)
	}

	if data.HasAdapter {
		targets = append(targets, filepath.Join(root, "infrastructure", data.Dialect, data.Package+"_repository.go"))
	}

	return targets
}

// domainTarget returns domain/<package>/<file> under root.
func domainTarget(root string, data modelData, file string) string {
	return filepath.Join(root, "domain", data.Package, file)
}

// migrationTarget returns database/migrations/<timestamp>_<name>.<dir>.sql.
func migrationTarget(root string, data modelData, direction string) string {
	name := data.Timestamp + "_" + data.MigrationName + "." + direction + ".sql"

	return filepath.Join(root, "database", "migrations", name)
}

// scaffold renders every model artifact and wires the catalog and boot file.
func scaffold(
	ctx context.Context,
	svc *generator.Service,
	root string,
	data modelData,
	opts generator.Options,
	snippet io.Writer,
) ([]generator.Action, error) {
	coreActions, err := svc.Run(ctx, "model", root, data, opts)
	if err != nil {
		return coreActions, err
	}

	actions := append([]generator.Action{}, coreActions...)

	add := func(templatePath, target string) error {
		act, err := svc.RenderFile(ctx, templatePath, target, data, opts)
		if err != nil {
			return err
		}

		actions = append(actions, act)

		return nil
	}

	if data.HasMigration {
		if err := add("templates/model/migration.up.sql.tmpl", migrationTarget(root, data, "up")); err != nil {
			return actions, err
		}

		if err := add("templates/model/migration.down.sql.tmpl", migrationTarget(root, data, "down")); err != nil {
			return actions, err
		}
	}

	if data.HasAdapter {
		target := filepath.Join(root, "infrastructure", data.Dialect, data.Package+"_repository.go")
		if err := add("templates/model/adapter.go.tmpl", target); err != nil {
			return actions, err
		}
	}

	catalogActions, err := scaffoldCatalog(ctx, svc, root, data, opts, snippet)
	if err != nil {
		return actions, err
	}

	actions = append(actions, catalogActions...)
	bootActions, err := wireBoot(svc, root, opts, snippet)
	if err != nil {
		return actions, err
	}

	actions = append(actions, bootActions...)

	return actions, nil
}

// scaffoldCatalog creates app/provider/models.go on first run or wires the new
// model above // hex:models in an existing catalog.
func scaffoldCatalog(
	ctx context.Context,
	svc *generator.Service,
	root string,
	data modelData,
	opts generator.Options,
	snippet io.Writer,
) ([]generator.Action, error) {
	modelsFile := filepath.Join(root, "app", "provider", "models.go")

	_, statErr := os.Stat(modelsFile)

	switch {
	case errors.Is(statErr, fs.ErrNotExist):
		act, err := svc.RenderFile(ctx, "templates/model/models.go.tmpl", modelsFile, data, opts)
		if err != nil {
			return nil, err
		}

		return []generator.Action{act}, nil
	case statErr != nil:
		return nil, fmt.Errorf("stat %s: %w", modelsFile, statErr)
	}

	if !hasMarker(modelsFile, modelsMarker) {
		printCatalogSnippet(snippet, data)

		return []generator.Action{{
			Kind:   "skip",
			Path:   modelsFile,
			Detail: "no " + modelsMarker + " marker; add " + data.ModelDefine + " manually",
		}}, nil
	}

	var actions []generator.Action

	var (
		act *generator.Action
		err error
	)

	if data.DomainImportAlias != "" {
		act, err = svc.WireImportAlias(modelsFile, data.DomainImportAlias, data.DomainImportPath, opts)
	} else {
		act, err = svc.WireImport(modelsFile, data.DomainImportPath, opts)
	}

	if err != nil {
		return actions, err
	}

	if act != nil {
		actions = append(actions, *act)
	}

	act, err = svc.WireMarker(modelsFile, modelsMarker, data.ModelDefine+",", "added "+data.Name, opts)
	if err != nil {
		return actions, err
	}

	if act != nil {
		actions = append(actions, *act)
	}

	return actions, nil
}

// wireBoot registers provider.Models() above // hex:providers in app/boot.go.
func wireBoot(
	svc *generator.Service,
	root string,
	opts generator.Options,
	snippet io.Writer,
) ([]generator.Action, error) {
	bootFile := filepath.Join(root, "app", "boot.go")
	if !hasMarker(bootFile, providersMarker) {
		printBootSnippet(snippet)

		return []generator.Action{{
			Kind:   "skip",
			Path:   bootFile,
			Detail: "no " + providersMarker + " marker; register provider.Models() manually",
		}}, nil
	}

	act, err := svc.WireMarker(bootFile, providersMarker, providerModelsWire, "added provider.Models", opts)
	if err != nil {
		return nil, err
	}

	if act == nil {
		return nil, nil
	}

	return []generator.Action{*act}, nil
}

// hasMarker reports whether path carries marker as a bare line.
func hasMarker(path, marker string) bool {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is under the generator project root
	if err != nil {
		return false
	}

	for _, line := range strings.Split(string(source), "\n") {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}

	return false
}

// printCatalogSnippet explains how to add a model to an unmarked catalog file.
func printCatalogSnippet(w io.Writer, data modelData) {
	alias := data.DomainImportAlias
	if alias != "" {
		alias += " "
	}

	_, _ = fmt.Fprintf(w, `app/provider/models.go has no %s marker; add the %s entry yourself:

	import %s%q

	...
	%s,
	...
`, modelsMarker, data.ModelDefine, alias, data.DomainImportPath, data.ModelDefine)
}

// printBootSnippet explains how to register the catalog provider manually.
func printBootSnippet(w io.Writer) {
	_, _ = fmt.Fprintf(w, `app/boot.go has no %s marker; register the model catalog provider yourself:

	return kernel.Register(
		provider.Models(),
		...
	)
`, providersMarker)
}
