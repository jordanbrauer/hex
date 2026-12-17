package lua

import (
	"bytes"
	"fmt"
	"io/fs"
	"strings"

	gherkin "github.com/cucumber/gherkin/go/v33"
	"github.com/cucumber/messages/go/v28"
)

// Validate checks every feature step in the suite against the registered Go
// and Lua step expressions before gobdd runs. It reports all problems
// together: unknown steps (including scenario-outline rows, which would
// otherwise panic inside gobdd), undeclared doc strings or data tables on Lua
// steps, and arity mismatches. Validate only inspects the features; it does
// not run scenarios.
func (s *Suite) Validate() error {
	var issues []string

	for _, file := range s.featureFiles {
		data, err := fs.ReadFile(s.fsys, file)
		if err != nil {
			issues = append(issues, fmt.Sprintf("%s: read feature: %v", file, err))

			continue
		}

		doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(data), (&messages.Incrementing{}).NewId)
		if err != nil {
			issues = append(issues, fmt.Sprintf("%s: parse feature: %v", file, err))

			continue
		}

		if doc.Feature == nil {
			continue
		}

		validator := &stepValidator{suite: s, file: file, issues: &issues}
		validator.checkFeature(doc.Feature)
	}

	if len(issues) == 0 {
		return nil
	}

	return fmt.Errorf("bdd/lua: %d step validation error(s):\n  %s", len(issues), strings.Join(issues, "\n  "))
}

// stepValidator accumulates pre-flight issues for one feature file.
type stepValidator struct {
	suite  *Suite
	file   string
	issues *[]string
}

func (v *stepValidator) add(step *messages.Step, format string, args ...any) {
	location := v.file
	if step != nil && step.Location != nil && step.Location.Line > 0 {
		location = fmt.Sprintf("%s:%d", v.file, step.Location.Line)
	}

	*v.issues = append(*v.issues, location+": "+fmt.Sprintf(format, args...))
}

func (v *stepValidator) checkFeature(feature *messages.Feature) {
	if v.suite.shouldSkipTags(feature.Tags) {
		return
	}

	for _, child := range feature.Children {
		switch {
		case child.Background != nil:
			v.checkSteps(child.Background.Steps, "")
		case child.Rule != nil:
			v.checkRule(child.Rule, feature.Tags)
		case child.Scenario != nil:
			v.checkScenario(child.Scenario, feature.Tags)
		}
	}
}

func (v *stepValidator) checkRule(rule *messages.Rule, parentTags []*messages.Tag) {
	ruleTags := appendTags(parentTags, rule.Tags)
	if v.suite.shouldSkipTags(ruleTags) {
		return
	}

	for _, child := range rule.Children {
		switch {
		case child.Background != nil:
			v.checkSteps(child.Background.Steps, "")
		case child.Scenario != nil:
			v.checkScenario(child.Scenario, ruleTags)
		}
	}
}

func (v *stepValidator) checkScenario(scenario *messages.Scenario, parentTags []*messages.Tag) {
	if v.suite.shouldSkipScenarioTags(appendTags(parentTags, scenario.Tags)) {
		return
	}

	if len(scenario.Examples) == 0 {
		v.checkSteps(scenario.Steps, scenario.Name)

		return
	}

	// Mirror gobdd's outline expansion: each examples row substitutes its
	// column values into the step text before the step is looked up. An
	// unmatched expanded row would panic gobdd, so it must be caught here.
	for _, example := range scenario.Examples {
		if example == nil || example.TableHeader == nil {
			continue
		}

		headers := cellValues(example.TableHeader)

		for _, row := range example.TableBody {
			if row == nil {
				continue
			}

			values := cellValues(row)

			for _, step := range scenario.Steps {
				v.checkStep(expandOutlineStep(step, headers, values), scenario.Name)
			}
		}
	}
}

func (v *stepValidator) checkSteps(steps []*messages.Step, scenarioName string) {
	for _, step := range steps {
		v.checkStep(step, scenarioName)
	}
}

func (v *stepValidator) checkStep(step *messages.Step, scenarioName string) {
	if step == nil {
		return
	}

	pattern := v.suite.findStep(step.Text)
	if pattern == nil {
		v.add(step, "unknown step %q (scenario %q): no registered expression matches", step.Text, scenarioName)

		return
	}

	captures := pattern.re.NumSubexp()
	hasDoc := step.DocString != nil
	hasTable := step.DataTable != nil
	actual := captures

	if hasDoc {
		actual++
	}

	if hasTable {
		actual++
	}

	if pattern.lua {
		v.checkLuaArguments(step, pattern, captures, hasDoc, hasTable, actual)

		return
	}

	if pattern.arity >= 0 && actual != pattern.arity {
		v.add(step, "step %q supplies %d parameter(s) but its Go definition expects %d", step.Text, actual, pattern.arity)
	}
}

// checkLuaArguments reports undeclared or missing doc-string/data-table
// options for a Lua step, plus any remaining arity mismatch.
func (v *stepValidator) checkLuaArguments(
	step *messages.Step,
	pattern *stepPattern,
	captures int,
	hasDoc, hasTable bool,
	actual int,
) {
	reported := false

	if hasDoc && !pattern.docstring {
		v.add(step, "step %q has a doc string but its definition did not declare { docstring = true }", step.Text)
		reported = true
	}

	if !hasDoc && pattern.docstring {
		v.add(step, "step %q has no doc string but its definition declares { docstring = true }", step.Text)
		reported = true
	}

	if hasTable && !pattern.table {
		v.add(step, "step %q has a data table but its definition did not declare { table = true }", step.Text)
		reported = true
	}

	if !hasTable && pattern.table {
		v.add(step, "step %q has no data table but its definition declares { table = true }", step.Text)
		reported = true
	}

	want := captures
	if pattern.docstring {
		want++
	}

	if pattern.table {
		want++
	}

	if !reported && actual != want {
		v.add(step, "step %q supplies %d parameter(s) but its Lua definition expects %d", step.Text, actual, want)
	}
}

// findStep mirrors gobdd's findStepDef: the matching expression with the most
// non-overlapping matches wins; ties keep the earlier registration.
func (s *Suite) findStep(text string) *stepPattern {
	var found *stepPattern

	best := 0

	for i := range s.patterns {
		pattern := &s.patterns[i]
		if !pattern.re.MatchString(text) {
			continue
		}

		if matches := len(pattern.re.FindAllString(text, -1)); matches > best {
			best = matches
			found = pattern
		}
	}

	return found
}

func cellValues(row *messages.TableRow) []string {
	values := make([]string, 0, len(row.Cells))

	for _, cell := range row.Cells {
		if cell == nil {
			values = append(values, "")

			continue
		}

		values = append(values, cell.Value)
	}

	return values
}

func expandOutlineStep(step *messages.Step, headers, values []string) *messages.Step {
	clone := *step
	text := step.Text

	for i, header := range headers {
		if i >= len(values) {
			break
		}

		text = strings.ReplaceAll(text, "<"+header+">", values[i])
	}

	clone.Text = text

	return &clone
}

func appendTags(a, b []*messages.Tag) []*messages.Tag {
	out := make([]*messages.Tag, 0, len(a)+len(b))
	out = append(out, a...)
	out = append(out, b...)

	return out
}

func containsTag(tags []string, name string) bool {
	for _, tag := range tags {
		if tag == name {
			return true
		}
	}

	return false
}

// shouldSkipTags mirrors gobdd's feature/rule ignore-tag rule.
func (s *Suite) shouldSkipTags(tags []*messages.Tag) bool {
	for _, tag := range tags {
		if tag != nil && containsTag(s.ignoredTags, tag.Name) {
			return true
		}
	}

	return false
}

// shouldSkipScenarioTags mirrors gobdd's scenario tag filtering so pre-flight
// validation does not report steps in scenarios that Run will skip.
func (s *Suite) shouldSkipScenarioTags(tags []*messages.Tag) bool {
	if s.shouldSkipTags(tags) {
		return true
	}

	if len(s.tags) == 0 {
		return false
	}

	for _, tag := range tags {
		if tag != nil && containsTag(s.tags, tag.Name) {
			return false
		}
	}

	return true
}
