package kong

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestConfigFlag(t *testing.T) {
	var cli struct {
		Config ConfigFlag
		Flag   string
	}

	w, err := os.CreateTemp(t.TempDir(), "")
	assert.NoError(t, err)
	w.WriteString(`{"flag": "hello world"}`) //nolint: errcheck
	w.Close()

	p := Must(&cli, Configuration(JSON))
	_, err = p.Parse([]string{"--config", w.Name()})
	assert.NoError(t, err)
	assert.Equal(t, "hello world", cli.Flag)
}

func TestVersionFlag(t *testing.T) {
	var cli struct {
		Version VersionFlag
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"--version"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

func TestVersionFlagIgnoresFalseEnv(t *testing.T) {
	for _, envar := range []string{"false", "0"} {
		t.Run(envar, func(t *testing.T) {
			t.Setenv("APP_VERSION", envar)
			var cli struct {
				Version VersionFlag
				Command struct{} `cmd:""`
			}
			w := &strings.Builder{}
			p, err := New(&cli, DefaultEnvars("APP"), Vars{"version": "0.1.1"})
			assert.NoError(t, err)
			p.Stdout = w
			p.Exit = func(s int) { t.Fatalf("unexpected exit(%d)", s) }

			ctx, err := p.Parse([]string{"command"})
			assert.NoError(t, err)
			assert.Equal(t, "command", ctx.Command())
			assert.Equal(t, "", w.String())
		})
	}
}

func TestVersionFlagInvalidEnv(t *testing.T) {
	t.Setenv("APP_VERSION", "")
	var cli struct {
		Version VersionFlag
		Command struct{} `cmd:""`
	}
	w := &strings.Builder{}
	p, err := New(&cli, DefaultEnvars("APP"), Vars{"version": "0.1.1"})
	assert.NoError(t, err)
	p.Stdout = w
	p.Exit = func(s int) { t.Fatalf("unexpected exit(%d)", s) }

	_, err = p.Parse([]string{"command"})
	assert.Error(t, err)
	assert.Equal(t, "", w.String())
}

func TestVersionFlagPointer(t *testing.T) {
	var cli struct {
		Version *VersionFlag
	}
	version := VersionFlag(true)
	cli.Version = &version
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"--version"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

func TestVersionFlagPointerNil(t *testing.T) {
	var cli struct {
		Version *VersionFlag
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"--version"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

func TestVersionFlagPointerEnv(t *testing.T) {
	t.Setenv("APP_VERSION", "true")
	var cli struct {
		Version *VersionFlag
		Command struct{} `cmd:""`
	}
	w := &strings.Builder{}
	p := Must(&cli, DefaultEnvars("APP"), Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"command"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

func TestVersionFlagPointerDefault(t *testing.T) {
	var cli struct {
		Version *VersionFlag `default:"true"`
		Command struct{}     `cmd:""`
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"command"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

type onOffMapper struct{}

func (onOffMapper) Decode(ctx *DecodeContext, target reflect.Value) error {
	switch ctx.Scan.Pop().Value {
	case "on":
		target.SetBool(true)
	case "off":
		target.SetBool(false)
	default:
		return fmt.Errorf("expected on or off")
	}
	return nil
}

func TestVersionFlagCustomMapperEnv(t *testing.T) {
	t.Setenv("APP_VERSION", "on")
	var cli struct {
		Version VersionFlag
		Command struct{} `cmd:""`
	}
	w := &strings.Builder{}
	p := Must(
		&cli,
		DefaultEnvars("APP"),
		TypeMapper(reflect.TypeOf(VersionFlag(false)), onOffMapper{}),
		Vars{"version": "0.1.1"},
	)
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"command"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

func TestVersionFlagCustomMapperDefault(t *testing.T) {
	var cli struct {
		Version VersionFlag `default:"on"`
		Command struct{}    `cmd:""`
	}
	w := &strings.Builder{}
	p := Must(
		&cli,
		TypeMapper(reflect.TypeOf(VersionFlag(false)), onOffMapper{}),
		Vars{"version": "0.1.1"},
	)
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"command"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

// pointerVersionMapper is registered for *VersionFlag and requires Kong to
// allocate the pointer target before decoding, as Value.Parse does.
type pointerVersionMapper struct{}

func (pointerVersionMapper) Decode(ctx *DecodeContext, target reflect.Value) error {
	if target.Kind() != reflect.Pointer || target.IsNil() {
		return fmt.Errorf("expected an allocated pointer target")
	}
	enabled, err := parseBoolToken(ctx.Scan.Pop())
	if err != nil {
		return err
	}
	target.Elem().SetBool(enabled)
	return nil
}

func TestVersionFlagPointerMapperEnv(t *testing.T) {
	t.Setenv("APP_VERSION", "true")
	var cli struct {
		Version *VersionFlag
		Command struct{} `cmd:""`
	}
	w := &strings.Builder{}
	p := Must(
		&cli,
		DefaultEnvars("APP"),
		TypeMapper(reflect.TypeOf((*VersionFlag)(nil)), pointerVersionMapper{}),
		Vars{"version": "0.1.1"},
	)
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"command"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

// versionMapperWrapper is a BoolMapperValue that embeds VersionFlag.
type versionMapperWrapper struct{ VersionFlag }

func (v *versionMapperWrapper) Decode(ctx *DecodeContext) error {
	if ctx.Scan.Peek().Type == FlagValueToken {
		enabled, err := parseBoolToken(ctx.Scan.Pop())
		if err != nil {
			return err
		}
		v.VersionFlag = VersionFlag(enabled)
		return nil
	}
	v.VersionFlag = true
	return nil
}

func (v *versionMapperWrapper) IsBool() bool { return true }

func TestVersionFlagEmbeddedMapper(t *testing.T) {
	t.Run("Argv", func(t *testing.T) {
		var cli struct {
			Version versionMapperWrapper
		}
		w := &strings.Builder{}
		p := Must(&cli, Vars{"version": "0.1.1"})
		p.Stdout = w
		called := 1
		p.Exit = func(s int) { called = s }

		_, err := p.Parse([]string{"--version"})
		assert.NoError(t, err)
		assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
		assert.Equal(t, 0, called)
	})

	t.Run("Env", func(t *testing.T) {
		t.Setenv("APP_VERSION", "true")
		var cli struct {
			Version versionMapperWrapper
			Command struct{} `cmd:""`
		}
		w := &strings.Builder{}
		p := Must(&cli, DefaultEnvars("APP"), Vars{"version": "0.1.1"})
		p.Stdout = w
		called := 1
		p.Exit = func(s int) { called = s }

		_, err := p.Parse([]string{"command"})
		assert.NoError(t, err)
		assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
		assert.Equal(t, 0, called)
	})

	t.Run("Default", func(t *testing.T) {
		var cli struct {
			Version versionMapperWrapper `default:"true"`
			Command struct{}             `cmd:""`
		}
		w := &strings.Builder{}
		p := Must(&cli, Vars{"version": "0.1.1"})
		p.Stdout = w
		called := 1
		p.Exit = func(s int) { called = s }

		_, err := p.Parse([]string{"command"})
		assert.NoError(t, err)
		assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
		assert.Equal(t, 0, called)
	})
}

// BaseVersion embeds VersionFlag and is a BoolMapperValue itself.
type BaseVersion struct{ VersionFlag }

func (v *BaseVersion) Decode(ctx *DecodeContext) error {
	if ctx.Scan.Peek().Type == FlagValueToken {
		enabled, err := parseBoolToken(ctx.Scan.Pop())
		if err != nil {
			return err
		}
		v.VersionFlag = VersionFlag(enabled)
		return nil
	}
	v.VersionFlag = true
	return nil
}

func (v *BaseVersion) IsBool() bool { return true }

// ReleaseVersion nests the version wrapper one level deeper, promoting the
// mapper methods so both hook discovery and value resolution must recurse
// through embedded fields.
type ReleaseVersion struct{ BaseVersion }

func TestVersionFlagNestedEmbeddedMapper(t *testing.T) {
	var cli struct {
		Version ReleaseVersion
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"--version"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

// VersionCommand embeds VersionFlag in a command, so the promoted hook runs on
// the command's trace rather than on a flag trace.
type VersionCommand struct{ VersionFlag }

func TestVersionFlagOnVersionCommand(t *testing.T) {
	var cli struct {
		Version VersionCommand `cmd:"" name:"version"`
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"version"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

// VersionArgument embeds VersionFlag in a branching positional argument whose
// first positional selects the branch. The promoted hook runs on the selected
// argument's trace, which has no Flag.
type VersionArgument struct {
	VersionFlag
	Version string `arg:""`
}

func TestVersionFlagOnVersionArgument(t *testing.T) {
	var cli struct {
		Version VersionArgument `arg:""`
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"version"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

// VersionArgumentWithFlag also exposes a parsed boolean version flag on the
// argument node, which must not be overridden by merely selecting the branch.
type VersionArgumentWithFlag struct {
	VersionFlag
	Version string      `arg:""`
	Force   VersionFlag `name:"version"`
}

func TestVersionFlagOnVersionArgumentExplicitFalse(t *testing.T) {
	var cli struct {
		Version VersionArgumentWithFlag `arg:""`
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"version", "--version=false"})
	assert.NoError(t, err)
	assert.Equal(t, "", strings.TrimSpace(w.String()))
	assert.Equal(t, 1, called)
}

// RecursiveValue is a mapped type that embeds itself through an anonymous
// pointer field, so its type graph is cyclic. Detecting a VersionFlag among
// the argument's flags must not recurse into it forever.
type RecursiveValue struct {
	*RecursiveValue
}

func (r *RecursiveValue) Decode(ctx *DecodeContext) error {
	_, err := ctx.Scan.PopValue("value")
	return err
}

// VersionArgumentWithRecursiveFlag carries an unrelated, unset recursive
// mapped flag alongside the promoted version hook. Selecting the branch checks
// every flag on the argument, including this one.
type VersionArgumentWithRecursiveFlag struct {
	VersionFlag
	Version string         `arg:""`
	Rec     RecursiveValue `name:"rec"`
}

func TestVersionFlagOnVersionArgumentWithRecursiveFlag(t *testing.T) {
	var cli struct {
		Version VersionArgumentWithRecursiveFlag `arg:""`
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"version"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

// VersionPositional is a non-branching positional mapped value that promotes
// the version hook. Its trace has neither Flag nor Argument set, so the parsed
// positional value itself must be inspected.
type VersionPositional struct{ VersionFlag }

func (v *VersionPositional) Decode(ctx *DecodeContext) error {
	if _, err := ctx.Scan.PopValue("value"); err != nil {
		return err
	}
	v.VersionFlag = true
	return nil
}

func TestVersionFlagOnMappedPositional(t *testing.T) {
	var cli struct {
		Version VersionPositional `arg:""`
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"on"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

// unexportedVersionBase embeds VersionFlag behind an unexported anonymous
// field, exercising getMethods' promoted-method fallback.
type unexportedVersionBase struct{ VersionFlag }

func (v *unexportedVersionBase) Decode(ctx *DecodeContext) error {
	if ctx.Scan.Peek().Type == FlagValueToken {
		enabled, err := parseBoolToken(ctx.Scan.Pop())
		if err != nil {
			return err
		}
		v.VersionFlag = VersionFlag(enabled)
		return nil
	}
	v.VersionFlag = true
	return nil
}

func (v *unexportedVersionBase) IsBool() bool { return true }

type unexportedVersionWrapper struct{ unexportedVersionBase }

func TestVersionFlagUnexportedBaseMapper(t *testing.T) {
	var cli struct {
		Version unexportedVersionWrapper
		Command struct{} `cmd:"" name:"run"`
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	// The fake Exit returns, so Parse still reaches missing-command validation;
	// the hook must have printed the version and asked to exit first.
	_, err := p.Parse([]string{"--version"})
	assert.Error(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

// cyclicVersionBase embeds VersionFlag behind an unexported anonymous base and
// points back at itself, so the parsed value is a cycle. Hook discovery skips
// unexported bases, but reading the promoted flag must still terminate.
type cyclicVersionBase struct {
	VersionFlag
	*cyclicVersionBase
}

func (c *cyclicVersionBase) Decode(ctx *DecodeContext) error {
	if ctx.Scan.Peek().Type == FlagValueToken {
		if _, err := ctx.Scan.PopValue("value"); err != nil {
			return err
		}
	}
	c.cyclicVersionBase = c
	c.VersionFlag = true
	return nil
}

func (c *cyclicVersionBase) IsBool() bool { return true }

type cyclicVersionWrapper struct{ cyclicVersionBase }

func TestVersionFlagAnonymousPointerCycle(t *testing.T) {
	var cli struct {
		Version cyclicVersionWrapper
	}
	w := &strings.Builder{}
	p := Must(&cli, Vars{"version": "0.1.1"})
	p.Stdout = w
	called := 1
	p.Exit = func(s int) { called = s }

	_, err := p.Parse([]string{"--version"})
	assert.NoError(t, err)
	assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
	assert.Equal(t, 0, called)
}

// TestVersionFlagOnApplicationNode covers a root grammar that embeds
// VersionFlag directly. The promoted hook runs on the application trace, which
// has no Flag, Argument or Positional, so the embedded value itself decides.
func TestVersionFlagOnApplicationNode(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("%v", enabled), func(t *testing.T) {
			cli := struct{ VersionFlag }{VersionFlag(enabled)}
			w := &strings.Builder{}
			p := Must(&cli, Vars{"version": "0.1.1"})
			p.Stdout = w
			called := 1
			p.Exit = func(s int) { called = s }

			_, err := p.Parse(nil)
			assert.NoError(t, err)
			if enabled {
				assert.Equal(t, "0.1.1", strings.TrimSpace(w.String()))
				assert.Equal(t, 0, called)
			} else {
				assert.Equal(t, "", strings.TrimSpace(w.String()))
				assert.Equal(t, 1, called)
			}
		})
	}
}

func TestChangeDirFlag(t *testing.T) {
	cwd, err := os.Getwd()
	assert.NoError(t, err)
	defer os.Chdir(cwd) //nolint: errcheck

	dir := t.TempDir()
	file := filepath.Join(dir, "out.txt")
	err = os.WriteFile(file, []byte("foobar"), 0o600)
	assert.NoError(t, err)

	var cli struct {
		ChangeDir ChangeDirFlag `short:"C"`
		Path      string        `arg:"" type:"existingfile"`
	}

	p := Must(&cli)
	_, err = p.Parse([]string{"-C", dir, "out.txt"})
	assert.NoError(t, err)
	if runtime.GOOS != "windows" {
		file, err = filepath.EvalSymlinks(file) // Needed because OSX uses a symlinked tmp dir.
		assert.NoError(t, err)
	}
	assert.Equal(t, file, cli.Path)
}
