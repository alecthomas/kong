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

// BeforeReset writes the version variable and terminates with a 0 exit status.
//
// Nothing is written if the flag is false, eg. --version=false.
func (v VersionFlag) BeforeReset(app *Kong, vars Vars, ctx *Context, trace *Path) error {
	if !versionFlagEnabled(ctx, trace) {
		return nil
	}
	fmt.Fprintln(app.Stdout, vars["version"])
	app.Exit(0)
	return nil
}

// versionFlagEnabled reports whether the VersionFlag that triggered a
// BeforeReset hook is true. The target is not set yet at that point, so the
// value parsed from the command line, or else the default, is checked.
func versionFlagEnabled(ctx *Context, trace *Path) bool {
	flag := trace.Flag
	if flag == nil {
		// The hook was promoted to a command or argument node.
		return true
	}
	if value, ok := ctx.values[flag.Value]; ok && value.Kind() == reflect.Bool {
		return value.Bool()
	}
	if flag.HasDefault {
		enabled, err := parseBoolToken(Token{Value: flag.Default})
		return err == nil && enabled
	}
	return true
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
