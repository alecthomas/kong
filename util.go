package kong

import (
	"fmt"
	"os"
	"reflect"
)

// ConfigFlag uses the configured (via kong.Configuration(loader)) configuration loader to load configuration
// from a file specified by a flag.
//
// Use this as a flag value to support loading of custom configuration via a flag.
type ConfigFlag string

// BeforeResolve adds a resolver.
func (c ConfigFlag) BeforeResolve(kong *Kong, ctx *Context, trace *Path) error {
	if kong.loader == nil {
		return fmt.Errorf("kong must be configured with kong.Configuration(...)")
	}
	path := string(ctx.FlagValue(trace.Flag).(ConfigFlag)) //nolint
	resolver, err := kong.LoadConfig(path)
	if err != nil {
		return err
	}
	ctx.AddResolver(resolver)
	return nil
}

// VersionFlag is a flag type that can be used to display a version number, stored in the "version" variable.
type VersionFlag bool

var versionFlagType = reflect.TypeOf(VersionFlag(false))

// BeforeReset writes the version variable and terminates with a 0 exit status.
//
// A pointer receiver keeps the hook safe when a *VersionFlag field is still
// nil at BeforeReset time (Apply runs later).
func (*VersionFlag) BeforeReset(app *Kong, vars Vars, ctx *Context, trace *Path) error {
	if !versionFlagEnabled(ctx, trace) {
		return nil
	}
	fmt.Fprintln(app.Stdout, vars["version"])
	app.Exit(0)
	return nil
}

// versionFlagEnabled reports whether the version flag is actually enabled.
//
// BeforeReset also runs for flags that were not given on the command line, so
// the receiver alone is not enough: an environment variable set to "false" or
// "0" must not print the version, and an invalid environment value must be
// reported by Reset() instead of being masked by an exit.
func versionFlagEnabled(ctx *Context, trace *Path) bool {
	if ctx == nil || trace == nil || trace.Flag == nil {
		return false
	}
	flag := trace.Flag
	if value, ok := ctx.values[flag.Value]; ok {
		return versionFlagTrue(value)
	}
	for _, env := range flag.Tag.Envs {
		raw, ok := os.LookupEnv(env)
		if !ok {
			continue
		}
		return versionFlagDecode(flag, raw)
	}
	if flag.HasDefault {
		return versionFlagDecode(flag, flag.Default)
	}
	return false
}

func versionFlagDecode(flag *Flag, raw string) bool {
	target := reflect.New(flag.Target.Type()).Elem()
	// Decode into a usable target, matching Value.Parse: mappers may be
	// registered on a pointer type and expect an allocated pointer.
	if target.Kind() == reflect.Pointer && target.IsNil() {
		target.Set(reflect.New(target.Type().Elem()))
	}
	err := flag.Mapper.Decode(
		&DecodeContext{
			Value: flag.Value,
			Scan:  ScanFromTokens(Token{Type: FlagValueToken, Value: raw}),
		},
		target,
	)
	return err == nil && versionFlagTrue(target)
}

func versionFlagTrue(value reflect.Value) bool {
	for value.Kind() == reflect.Interface && !value.IsNil() {
		value = value.Elem()
	}
	switch value.Kind() {
	case reflect.Pointer:
		return !value.IsNil() && versionFlagTrue(value.Elem())
	case reflect.Bool:
		return value.Bool()
	case reflect.Struct:
		// A mapped wrapper (BoolMapperValue) around VersionFlag: the parsed
		// value is the wrapper, so inspect the embedded flag itself. Walk
		// embedded fields the same way hook discovery does, so nested wrappers
		// such as struct{ BaseVersion } are found too.
		enabled := false
		walkEmbedded(value, func(v reflect.Value) {
			if !enabled && v.Type() == versionFlagType && v.Bool() {
				enabled = true
			}
		})
		return enabled
	}
	return false
}

// ChangeDirFlag changes the current working directory to a path specified by a flag
// early in the parsing process, changing how other flags resolve relative paths.
//
// Use this flag to provide a "git -C" like functionality.
//
// It is not compatible with custom named decoders, e.g., existingdir.
type ChangeDirFlag string

// Decode is used to create a side effect of changing the current working directory.
func (c ChangeDirFlag) Decode(ctx *DecodeContext) error {
	var path string
	err := ctx.Scan.PopValueInto("string", &path)
	if err != nil {
		return err
	}
	path = ExpandPath(path)
	ctx.Value.Target.Set(reflect.ValueOf(ChangeDirFlag(path)))
	return os.Chdir(path)
}
