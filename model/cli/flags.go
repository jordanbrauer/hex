package modelcli

import (
	"encoding/base64"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/jordanbrauer/hex/model/internal/clifield"
)

var timeType = reflect.TypeFor[time.Time]()

// flagSpec describes one CLI flag and the struct field it binds.
type flagSpec struct {
	name     string
	path     []int
	typ      reflect.Type
	usage    string
	slice    bool
	boolFlag bool
	typeName string
}

// textFlag is a pflag.Value that stores the raw command-line text and defers
// type parsing until the action handler binds it, so conversion failures carry
// model/action context instead of surfacing as bare flag-parse errors.
type textFlag struct {
	typeName string
	boolFlag bool
	slice    bool
	raw      string
	values   []string
}

// Set records one occurrence of the flag.
func (f *textFlag) Set(value string) error {
	if f.slice {
		f.values = append(f.values, value)

		return nil
	}

	f.raw = value

	return nil
}

// String returns the flag's textual value for help/serialization.
func (f *textFlag) String() string {
	if f.slice {
		return strings.Join(f.values, ",")
	}

	return f.raw
}

// Type returns the pflag type label shown in help.
func (f *textFlag) Type() string { return f.typeName }

// IsBoolFlag reports whether pflag may treat the flag as a bare boolean.
func (f *textFlag) IsBoolFlag() bool { return f.boolFlag }

// newFlagSpec validates that typ can be represented as a CLI flag and derives
// its help metadata.
func newFlagSpec(name string, path []int, typ reflect.Type, usage string) (flagSpec, error) {
	if name == "" {
		return flagSpec{}, fmt.Errorf("flag name is empty")
	}

	info, err := inspectFlagType(typ)
	if err != nil {
		return flagSpec{}, fmt.Errorf("flag %q: %w", name, err)
	}

	return flagSpec{
		name:     name,
		path:     path,
		typ:      typ,
		usage:    usage,
		slice:    info.slice,
		boolFlag: info.boolFlag,
		typeName: info.typeName,
	}, nil
}

type flagTypeInfo struct {
	typeName string
	slice    bool
	boolFlag bool
}

func inspectFlagType(t reflect.Type) (flagTypeInfo, error) {
	base := baseType(t)
	if base == nil {
		return flagTypeInfo{}, fmt.Errorf("unsupported type %v", t)
	}

	if base == timeType {
		return flagTypeInfo{typeName: "time"}, nil
	}

	if isBytesType(base) {
		return flagTypeInfo{typeName: "base64"}, nil
	}

	if base.Kind() == reflect.Slice {
		elem := baseType(base.Elem())
		if elem == nil || elem == timeType || isBytesType(elem) || elem.Kind() == reflect.Slice {
			return flagTypeInfo{}, fmt.Errorf("unsupported slice element type %s", base.Elem())
		}

		info, err := inspectScalarFlag(elem)
		if err != nil {
			return flagTypeInfo{}, err
		}

		info.typeName = pluralTypeName(info.typeName)
		info.slice = true
		info.boolFlag = false

		return info, nil
	}

	return inspectScalarFlag(base)
}

func inspectScalarFlag(t reflect.Type) (flagTypeInfo, error) {
	switch t.Kind() {
	case reflect.String:
		return flagTypeInfo{typeName: "string"}, nil
	case reflect.Bool:
		return flagTypeInfo{typeName: "bool", boolFlag: true}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return flagTypeInfo{typeName: t.Kind().String()}, nil
	default:
		return flagTypeInfo{}, fmt.Errorf("unsupported type %s", t)
	}
}

func pluralTypeName(name string) string {
	switch name {
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64",
		"float32", "float64":
		return "numbers"
	default:
		return name + "s"
	}
}

func baseType(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t
}

func isBytesType(t reflect.Type) bool {
	return t != nil && t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8
}

// registerFlags installs specs on flags as deferred text values.
func registerFlags(flags *pflag.FlagSet, specs []flagSpec) {
	for _, spec := range specs {
		value := &textFlag{
			typeName: spec.typeName,
			boolFlag: spec.boolFlag,
			slice:    spec.slice,
		}

		flag := flags.VarPF(value, spec.name, "", spec.usage)
		if spec.boolFlag {
			flag.NoOptDefVal = "true"
		}
	}
}

// bindFlags reads changed flags into target using spec field paths.
func bindFlags(cmd *cobra.Command, target reflect.Value, specs []flagSpec) error {
	for _, spec := range specs {
		flag := cmd.Flags().Lookup(spec.name)
		if flag == nil || !flag.Changed {
			continue
		}

		value, ok := flag.Value.(*textFlag)
		if !ok {
			continue
		}

		dst, err := clifield.SettableAt(target, spec.path)
		if err != nil {
			return fmt.Errorf("flag %q: %w", spec.name, err)
		}

		if spec.slice {
			err = assignTextSlice(dst, value.values)
		} else {
			err = assignText(dst, value.raw)
		}

		if err != nil {
			return fmt.Errorf("flag %q: %w", spec.name, err)
		}
	}

	return nil
}

// assignText parses raw command-line text into a settable destination value.
func assignText(dst reflect.Value, raw string) error {
	if !dst.IsValid() || !dst.CanSet() {
		return fmt.Errorf("field is not settable")
	}

	t := dst.Type()

	switch {
	case t.Kind() == reflect.Pointer:
		return assignTextPointer(dst, raw)
	case t == timeType:
		return assignTime(dst, raw)
	case isBytesType(t):
		return assignBytes(dst, raw)
	case t.Kind() == reflect.Slice:
		return assignTextSlice(dst, []string{raw})
	default:
		return assignScalar(dst, raw)
	}
}

func assignTextPointer(dst reflect.Value, raw string) error {
	elem := reflect.New(dst.Type().Elem())
	if err := assignText(elem.Elem(), raw); err != nil {
		return err
	}

	dst.Set(elem)

	return nil
}

func assignTime(dst reflect.Value, raw string) error {
	parsed, err := parseTime(raw)
	if err != nil {
		return err
	}

	dst.Set(reflect.ValueOf(parsed))

	return nil
}

func assignBytes(dst reflect.Value, raw string) error {
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return fmt.Errorf("invalid base64 value: %w", err)
	}

	slice := reflect.MakeSlice(dst.Type(), len(decoded), len(decoded))
	for i := range decoded {
		slice.Index(i).SetUint(uint64(decoded[i]))
	}

	dst.Set(slice)

	return nil
}

func assignScalar(dst reflect.Value, raw string) error {
	switch dst.Kind() {
	case reflect.String:
		dst.SetString(raw)

		return nil
	case reflect.Bool:
		return assignBool(dst, raw)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return assignInt(dst, raw)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return assignUint(dst, raw)
	case reflect.Float32, reflect.Float64:
		return assignFloat(dst, raw)
	default:
		return fmt.Errorf("unsupported field type %s", dst.Type())
	}
}

func assignBool(dst reflect.Value, raw string) error {
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fmt.Errorf("invalid boolean %q: %w", raw, err)
	}

	dst.SetBool(value)

	return nil
}

func assignInt(dst reflect.Value, raw string) error {
	value, err := strconv.ParseInt(raw, 10, intBits(dst.Kind()))
	if err != nil {
		return fmt.Errorf("invalid integer %q: %w", raw, err)
	}

	dst.SetInt(value)

	return nil
}

func assignUint(dst reflect.Value, raw string) error {
	value, err := strconv.ParseUint(raw, 10, intBits(dst.Kind()))
	if err != nil {
		return fmt.Errorf("invalid unsigned integer %q: %w", raw, err)
	}

	dst.SetUint(value)

	return nil
}

func assignFloat(dst reflect.Value, raw string) error {
	bits := 64
	if dst.Kind() == reflect.Float32 {
		bits = 32
	}

	value, err := strconv.ParseFloat(raw, bits)
	if err != nil {
		return fmt.Errorf("invalid number %q: %w", raw, err)
	}

	dst.SetFloat(value)

	return nil
}

// assignTextSlice parses one or more comma-separated flag occurrences into a
// slice destination.
func assignTextSlice(dst reflect.Value, tokens []string) error {
	if !dst.IsValid() || !dst.CanSet() {
		return fmt.Errorf("field is not settable")
	}

	t := dst.Type()
	if t.Kind() == reflect.Pointer {
		elem := reflect.New(t.Elem())
		if err := assignTextSlice(elem.Elem(), tokens); err != nil {
			return err
		}

		dst.Set(elem)

		return nil
	}

	if t.Kind() != reflect.Slice {
		return fmt.Errorf("unsupported slice field type %s", t)
	}

	var parts []string
	for _, token := range tokens {
		for _, part := range strings.Split(token, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				parts = append(parts, part)
			}
		}
	}

	slice := reflect.MakeSlice(t, len(parts), len(parts))
	for i, part := range parts {
		if err := assignText(slice.Index(i), part); err != nil {
			return fmt.Errorf("[%d]: %w", i, err)
		}
	}

	dst.Set(slice)

	return nil
}

func parseTime(raw string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid RFC 3339 time %q: %w", raw, err)
		}
	}

	return parsed, nil
}

func intBits(kind reflect.Kind) int {
	switch kind {
	case reflect.Int8, reflect.Uint8:
		return 8
	case reflect.Int16, reflect.Uint16:
		return 16
	case reflect.Int32, reflect.Uint32:
		return 32
	default:
		return 64
	}
}
