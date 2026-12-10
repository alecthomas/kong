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
	if trace == nil {
		return false
	}
	// A command that embeds VersionFlag promotes BeforeReset to the command
	// itself. The hook then runs on the selected command's trace, which has no
	// Flag, so selecting the version command is what enables it.
	if trace.Command != nil {
		return true
	}
	// A root grammar that embeds VersionFlag promotes BeforeReset to the
	// application node. Selecting no node then cannot enable it, so read the
	// embedded value directly.
	if trace.App != nil {
		return versionFlagTrue(trace.App.Target)
	}
	if ctx == nil {
		return false
	}
	// A branching positional argument that embeds VersionFlag promotes the hook
	// to the argument node, so its trace also has no Flag. Selecting the branch
	// enables it like a command, but an explicit false value for that node's
	// version flag must still win over the selection.
	if trace.Argument != nil {
		for _, flag := range trace.Argument.Flags {
			if !versionFlagTypeEmbeds(flag.Value.Target.Type()) {
				continue
			}
			if enabled, ok := versionFlagValue(ctx, flag.Value); ok {
				return enabled
			}
		}
		return true
	}
	// A non-branching positional that promotes the hook from an embedded
	// VersionFlag has neither Flag nor Argument on its trace. Inspect the
	// parsed value directly; an explicit false must still lose.
	if trace.Positional != nil {
		enabled, ok := versionFlagValue(ctx, trace.Positional)
		return ok && enabled
	}
	if trace.Flag == nil {
		return false
	}
	enabled, ok := versionFlagValue(ctx, trace.Flag.Value)
	return ok && enabled
}

// versionFlagValue resolves the effective value of a version flag from the
// parsed command line, its environment variables, or its default. ok is false
// when none of those supplied a value.
func versionFlagValue(ctx *Context, value *Value) (enabled, ok bool) {
	if parsed, ok := ctx.values[value]; ok {
		return versionFlagTrue(parsed), true
	}
	for _, env := range value.Tag.Envs {
		if raw, ok := os.LookupEnv(env); ok {
			return versionFlagDecode(value, raw), true
		}
	}
	if value.HasDefault {
		return versionFlagDecode(value, value.Default), true
	}
	return false, false
}

// versionFlagTypeEmbeds reports whether t embeds VersionFlag, matching how the
// promoted hook is discovered.
func versionFlagTypeEmbeds(t reflect.Type) bool {
	return versionFlagTypeEmbedsSeen(t, map[reflect.Type]bool{})
}

func versionFlagTypeEmbedsSeen(t reflect.Type, seen map[reflect.Type]bool) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == versionFlagType {
		return true
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	// Mapped types may embed themselves through an anonymous pointer field,
	// giving their type graph a cycle. Stop before re-entering such a type.
	if seen[t] {
		return false
	}
	seen[t] = true
	for i := 0; i < t.NumField(); i++ {
		if t.Field(i).Anonymous && versionFlagTypeEmbedsSeen(t.Field(i).Type, seen) {
			return true
		}
	}
	return false
}

func versionFlagDecode(value *Value, raw string) bool {
	target := reflect.New(value.Target.Type()).Elem()
	// Decode into a usable target, matching Value.Parse: mappers may be
	// registered on a pointer type and expect an allocated pointer.
	if target.Kind() == reflect.Pointer && target.IsNil() {
		target.Set(reflect.New(target.Type().Elem()))
	}
	err := value.Mapper.Decode(
		&DecodeContext{
			Value: value,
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
		visit := func(v reflect.Value) {
			if !enabled && v.Type() == versionFlagType && v.Bool() {
				enabled = true
			}
		}
		walkEmbedded(value, visit)
		if !enabled {
			// getMethods falls back to a compiler-generated method wrapper for
			// unexported anonymous bases, but walkEmbedded cannot visit those
			// fields. Inspect them too, or a promoted version hook prints nothing.
			walkAnonymous(value, visit)
		}
		return enabled
	}
	return false
}

// anonymousVisit identifies an already visited pointer target.
type anonymousVisit struct {
	pointer uintptr
	typ     reflect.Type
}

// walkAnonymous calls visit on value and recursively on every anonymous field,
// including unexported ones, dereferencing pointers. It is only used to read a
// promoted VersionFlag and never for method discovery.
func walkAnonymous(value reflect.Value, visit func(reflect.Value)) {
	walkAnonymousSeen(value, visit, map[anonymousVisit]bool{})
}

func walkAnonymousSeen(value reflect.Value, visit func(reflect.Value), seen map[anonymousVisit]bool) {
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return
		}
		// Anonymous fields may form a value cycle, for example an embedded
		// pointer that a decoder points back at its parent. Visit each pointer
		// target once, keyed by identity so shared values are still inspected.
		key := anonymousVisit{pointer: value.Pointer(), typ: value.Type()}
		if seen[key] {
			return
		}
		seen[key] = true
		value = value.Elem()
	}
	if !value.IsValid() {
		return
	}
	visit(value)
	if value.Kind() != reflect.Struct {
		return
	}
	t := value.Type()
	for i := 0; i < value.NumField(); i++ {
		if !t.Field(i).Anonymous {
			continue
		}
		walkAnonymousSeen(value.Field(i), visit, seen)
	}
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
