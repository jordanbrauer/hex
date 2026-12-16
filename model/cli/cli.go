// Package modelcli is the Cobra CLI projection over hex models (ADR-0033).
//
// It programmatically builds Cobra command groups and subcommands from a
// model.Catalog's cached ModelSchema and Action metadata. Each model becomes a
// command group named after its collection (for example `widgets`) with one
// subcommand per enabled action: default index/show/store/update/destroy plus
// custom actions. Flags and positional arguments derive from model/action
// input metadata and the settled cli surface tags (defaulting to snake_case),
// and handlers bind inputs and invoke the shared model.Dispatcher directly, so
// validation, policy, hooks, transactions, and typed model errors stay in
// model core.
//
// The adapter is package-only and optional: hex/model never imports Cobra.
// Applications resolve the *model.Catalog in app/command/root.go after
// bootstrap, build the adapter with New, and call Mount on the root command
// (or use the package-level Mount helper) alongside hand-written Cobra
// commands and `.hex/command` Lua plugins. Existing commands are never
// replaced; a colliding command name fails mounting.
//
// Command output is JSON encoded to cmd.OutOrStdout() using cli surface names
// and visibility (fields tagged cli:"-" are omitted, and generic json/yaml/toml
// tags are never consulted). Errors are returned to Cobra with model/action
// context so the root command's error handling renders them consistently.
package modelcli

import (
	"fmt"
	"reflect"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/clifield"
)

// Options configures the model CLI projection. The zero value exposes every
// enabled action of every registered model as a subcommand of its collection
// group using default names.
type Options struct {
	// Dispatcher is the shared action dispatcher to call. Nil builds a default
	// dispatcher over the catalog.
	Dispatcher *model.Dispatcher

	// Models restricts which registered model names are exposed. Empty exposes
	// every registered model.
	Models []string

	// Actions optionally whitelists action names per model name. A model
	// without an entry exposes every action enabled on its schema.
	Actions map[string][]string

	// GroupNames optionally overrides the top-level command group name for a
	// model, keyed by model name. The default is the model's collection name.
	GroupNames map[string]string

	// ActionNames optionally overrides the subcommand name for a model action,
	// keyed by model name then action name. The default is the action name.
	ActionNames map[string]map[string]string
}

// Adapter is the immutable model CLI projection built by New. Its Cobra command
// tree can be inspected and mounted on any application root command.
type Adapter struct {
	catalog      *model.Catalog
	dispatcher   *model.Dispatcher
	groups       []*cobra.Command
	byModel      map[string]*cobra.Command
	byAction     map[string]map[string]*cobra.Command
	schemas      map[reflect.Type]*model.ModelSchema
	cachedFields map[reflect.Type][]clifield.Field
}

// New builds an Adapter from the catalog and options. Unknown or disabled
// model/action selections, invalid or colliding names, and inputs that cannot
// be represented as CLI flags fail here at startup.
func New(catalog *model.Catalog, opts Options) (*Adapter, error) {
	if catalog == nil {
		return nil, fmt.Errorf("modelcli: nil catalog")
	}

	dispatcher := opts.Dispatcher
	if dispatcher == nil {
		var err error

		dispatcher, err = model.NewDispatcher(catalog)
		if err != nil {
			return nil, fmt.Errorf("modelcli: create dispatcher: %w", err)
		}
	}

	if err := validateSelections(catalog, opts); err != nil {
		return nil, err
	}

	models, err := selectModels(catalog, opts.Models)
	if err != nil {
		return nil, err
	}

	selectedActions, err := selectAllActions(models, opts.Actions)
	if err != nil {
		return nil, err
	}

	if err := validateSelectedOverrides(selectedActions, opts); err != nil {
		return nil, err
	}

	adapter := &Adapter{
		catalog:    catalog,
		dispatcher: dispatcher,
		byModel:    make(map[string]*cobra.Command, len(models)),
		byAction:   make(map[string]map[string]*cobra.Command, len(models)),
	}

	usedGroups := make(map[string]string, len(models))

	for _, schema := range models {
		groupName := resolveGroupName(schema, opts.GroupNames)
		if err := validateCommandName(groupName); err != nil {
			return nil, fmt.Errorf("modelcli: model %s group name: %w", schema.Name(), err)
		}

		if previous, ok := usedGroups[groupName]; ok {
			return nil, fmt.Errorf("modelcli: group name %q is used by both %s and %s",
				groupName, previous, schema.Name())
		}

		usedGroups[groupName] = schema.Name()

		group, actionCmds, buildErr := adapter.buildGroup(
			schema, groupName, selectedActions[schema.Name()], opts.ActionNames)
		if buildErr != nil {
			return nil, buildErr
		}

		adapter.groups = append(adapter.groups, group)
		adapter.byModel[schema.Name()] = group
		adapter.byAction[schema.Name()] = actionCmds
	}

	adapter.prepareEncoding()

	return adapter, nil
}

// Mount builds an Adapter from catalog and options and mounts its command tree
// on root. It is a convenience helper for app/command/root.go wiring.
func Mount(root *cobra.Command, catalog *model.Catalog, opts Options) error {
	adapter, err := New(catalog, opts)
	if err != nil {
		return err
	}

	return adapter.Mount(root)
}

// Groups returns the generated top-level model group commands in model
// registration order. The slice is a fresh copy; commands are owned by the
// adapter.
func (a *Adapter) Groups() []*cobra.Command {
	if a == nil {
		return nil
	}

	out := make([]*cobra.Command, len(a.groups))
	copy(out, a.groups)

	return out
}

// Group returns the generated top-level command group for one registered Go
// model name.
func (a *Adapter) Group(modelName string) (*cobra.Command, bool) {
	if a == nil {
		return nil, false
	}

	group, ok := a.byModel[modelName]

	return group, ok
}

// Command returns the generated subcommand for one model action, looked up by
// the original action name even when ActionNames renamed the command.
func (a *Adapter) Command(modelName, actionName string) (*cobra.Command, bool) {
	if a == nil {
		return nil, false
	}

	actions, ok := a.byAction[modelName]
	if !ok {
		return nil, false
	}

	cmd, ok := actions[actionName]

	return cmd, ok
}

// Mount adds the adapter's model command groups to root without replacing
// existing commands. Hand-written Cobra commands and plugin commands with
// distinct names coexist untouched; a name collision fails before any command
// is added.
func (a *Adapter) Mount(root *cobra.Command) error {
	if a == nil {
		return fmt.Errorf("modelcli: nil adapter")
	}

	if root == nil {
		return fmt.Errorf("modelcli: nil root command")
	}

	existing := make(map[string]bool, len(root.Commands()))
	for _, cmd := range root.Commands() {
		existing[cmd.Name()] = true
	}

	for _, group := range a.groups {
		if existing[group.Name()] {
			return fmt.Errorf("modelcli: command %q is already registered on the root command", group.Name())
		}
	}

	root.AddCommand(a.groups...)

	return nil
}

func (a *Adapter) buildGroup(
	schema *model.ModelSchema,
	groupName string,
	actions []model.Action,
	overrides map[string]map[string]string,
) (*cobra.Command, map[string]*cobra.Command, error) {
	group := &cobra.Command{
		Use:   groupName,
		Short: fmt.Sprintf("Run %s model actions.", schema.Name()),
		Long: fmt.Sprintf("Commands for the hex/model %s model dispatched through the shared "+
			"model action dispatcher, so validation, policy, hooks, transactions, and "+
			"errors match the Go, HTTP, Lua, and MCP surfaces.", schema.Name()),
	}

	commands := make(map[string]*cobra.Command, len(actions))
	usedNames := make(map[string]string, len(actions))

	for _, action := range actions {
		commandName := resolveActionName(schema, action, overrides)
		if err := validateCommandName(commandName); err != nil {
			return nil, nil, fmt.Errorf("modelcli: model %s action %s: %w",
				schema.Name(), action.Name, err)
		}

		if previous, ok := usedNames[commandName]; ok {
			return nil, nil, fmt.Errorf("modelcli: model %s command name %q is used by both %s and %s",
				schema.Name(), commandName, previous, action.Name)
		}

		usedNames[commandName] = action.Name

		plan, err := buildActionPlan(schema, action, commandName)
		if err != nil {
			return nil, nil, fmt.Errorf("modelcli: model %s action %s: %w",
				schema.Name(), action.Name, err)
		}

		cmd := a.buildCommand(plan)
		group.AddCommand(cmd)
		commands[action.Name] = cmd
	}

	return group, commands, nil
}

func validateSelections(catalog *model.Catalog, opts Options) error {
	if err := validateActionSelections(catalog, opts.Actions); err != nil {
		return err
	}

	if err := validateGroupNameSelections(catalog, opts.GroupNames); err != nil {
		return err
	}

	return validateActionNameSelections(catalog, opts.ActionNames)
}

func validateActionSelections(catalog *model.Catalog, actions map[string][]string) error {
	for modelName, names := range actions {
		schema, ok := catalog.SchemaByName(modelName)
		if !ok {
			return fmt.Errorf("modelcli: Actions references unknown model %q", modelName)
		}

		for _, name := range names {
			if _, ok := schema.Action(name); !ok {
				return fmt.Errorf("modelcli: model %s action %q is not enabled", modelName, name)
			}
		}
	}

	return nil
}

func validateGroupNameSelections(catalog *model.Catalog, overrides map[string]string) error {
	for modelName, name := range overrides {
		if _, ok := catalog.SchemaByName(modelName); !ok {
			return fmt.Errorf("modelcli: GroupNames references unknown model %q", modelName)
		}

		if err := validateCommandName(name); err != nil {
			return fmt.Errorf("modelcli: model %s group name: %w", modelName, err)
		}
	}

	return nil
}

func validateActionNameSelections(catalog *model.Catalog, overrides map[string]map[string]string) error {
	for modelName, actions := range overrides {
		schema, ok := catalog.SchemaByName(modelName)
		if !ok {
			return fmt.Errorf("modelcli: ActionNames references unknown model %q", modelName)
		}

		for actionName, commandName := range actions {
			if _, ok := schema.Action(actionName); !ok {
				return fmt.Errorf("modelcli: model %s action %q is not enabled", modelName, actionName)
			}

			if err := validateCommandName(commandName); err != nil {
				return fmt.Errorf("modelcli: model %s action %s command name: %w",
					modelName, actionName, err)
			}
		}
	}

	return nil
}

func selectModels(catalog *model.Catalog, only []string) ([]*model.ModelSchema, error) {
	models := catalog.Models()
	if len(only) == 0 {
		return models, nil
	}

	wanted := make(map[string]bool, len(only))
	for _, name := range only {
		if _, ok := catalog.SchemaByName(name); !ok {
			return nil, fmt.Errorf("modelcli: Models references unknown model %q", name)
		}

		wanted[name] = true
	}

	selected := make([]*model.ModelSchema, 0, len(wanted))
	for _, schema := range models {
		if wanted[schema.Name()] {
			selected = append(selected, schema)
		}
	}

	return selected, nil
}

func selectAllActions(
	models []*model.ModelSchema,
	selections map[string][]string,
) (map[string][]model.Action, error) {
	selected := make(map[string][]model.Action, len(models))

	for _, schema := range models {
		actions, err := selectActions(schema, selections)
		if err != nil {
			return nil, err
		}

		selected[schema.Name()] = actions
	}

	return selected, nil
}

func selectActions(schema *model.ModelSchema, selections map[string][]string) ([]model.Action, error) {
	names, selected := selections[schema.Name()]
	if !selected {
		return schema.Actions(), nil
	}

	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		if _, ok := schema.Action(name); !ok {
			return nil, fmt.Errorf("modelcli: model %s action %q is not enabled", schema.Name(), name)
		}

		allowed[name] = true
	}

	actions := make([]model.Action, 0, len(allowed))
	for _, action := range schema.Actions() {
		if allowed[action.Name] {
			actions = append(actions, action)
		}
	}

	return actions, nil
}

func validateSelectedOverrides(
	selected map[string][]model.Action,
	opts Options,
) error {
	for modelName := range opts.Actions {
		if _, ok := selected[modelName]; !ok {
			return fmt.Errorf("modelcli: Actions references unselected model %q", modelName)
		}
	}

	for modelName := range opts.GroupNames {
		if _, ok := selected[modelName]; !ok {
			return fmt.Errorf("modelcli: GroupNames references unselected model %q", modelName)
		}
	}

	for modelName, actions := range opts.ActionNames {
		selectedActions, ok := selected[modelName]
		if !ok {
			return fmt.Errorf("modelcli: ActionNames references unselected model %q", modelName)
		}

		enabled := make(map[string]bool, len(selectedActions))
		for _, action := range selectedActions {
			enabled[action.Name] = true
		}

		for actionName := range actions {
			if !enabled[actionName] {
				return fmt.Errorf("modelcli: ActionNames references unselected model %s action %q",
					modelName, actionName)
			}
		}
	}

	return nil
}

func resolveGroupName(schema *model.ModelSchema, overrides map[string]string) string {
	if name, ok := overrides[schema.Name()]; ok {
		return name
	}

	return schema.Collection()
}

func resolveActionName(
	schema *model.ModelSchema,
	action model.Action,
	overrides map[string]map[string]string,
) string {
	if actions, ok := overrides[schema.Name()]; ok {
		if name, ok := actions[action.Name]; ok {
			return name
		}
	}

	return action.Name
}

func validateCommandName(name string) error {
	if name == "" {
		return fmt.Errorf("command name is empty")
	}

	if name[0] == '-' {
		return fmt.Errorf("command name %q must not start with '-'", name)
	}

	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			continue
		}

		return fmt.Errorf("command name %q contains unsupported character %q", name, r)
	}

	return nil
}
