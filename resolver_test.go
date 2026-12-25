package kong_test

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/alecthomas/kong"
)

type envMap map[string]string

func newEnvParser(t *testing.T, cli any, env envMap, options ...kong.Option) *kong.Kong {
	t.Helper()
	for name, value := range env {
		t.Setenv(name, value)
	}
	parser := mustNew(t, cli, options...)
	return parser
}

func TestEnvarsFlagBasic(t *testing.T) {
	var cli struct {
		String string `env:"KONG_STRING"`
		Slice  []int  `env:"KONG_SLICE"`
		Interp string `env:"${kongInterp}"`
	}
	kongInterpEnv := "KONG_INTERP"
	parser := newEnvParser(t, &cli,
		envMap{
			"KONG_STRING": "bye",
			"KONG_SLICE":  "5,2,9",
			"KONG_INTERP": "foo",
		},
		kong.Vars{
			"kongInterp": kongInterpEnv,
		},
	)

	_, err := parser.Parse([]string{})
	assert.NoError(t, err)
	assert.Equal(t, "bye", cli.String)
	assert.Equal(t, []int{5, 2, 9}, cli.Slice)
	assert.Equal(t, "foo", cli.Interp)
}

func TestEnvarsFlagMultiple(t *testing.T) {
	var cli struct {
		FirstENVPresent  string `env:"KONG_TEST1_1,KONG_TEST1_2"`
		SecondENVPresent string `env:"KONG_TEST2_1,KONG_TEST2_2"`
	}
	parser := newEnvParser(t, &cli,
		envMap{
			"KONG_TEST1_1": "value1.1",
			"KONG_TEST1_2": "value1.2",
			"KONG_TEST2_2": "value2.2",
		},
	)

	_, err := parser.Parse([]string{})
	assert.NoError(t, err)
	assert.Equal(t, "value1.1", cli.FirstENVPresent)
	assert.Equal(t, "value2.2", cli.SecondENVPresent)
}

func TestEnvarsFlagOverride(t *testing.T) {
	var cli struct {
		Flag string `env:"KONG_FLAG"`
	}
	parser := newEnvParser(t, &cli, envMap{"KONG_FLAG": "bye"})

	_, err := parser.Parse([]string{"--flag=hello"})
	assert.NoError(t, err)
	assert.Equal(t, "hello", cli.Flag)
}

func TestEnvarsTag(t *testing.T) {
	var cli struct {
		Slice []int `env:"KONG_NUMBERS"`
	}
	parser := newEnvParser(t, &cli, envMap{"KONG_NUMBERS": "5,2,9"})

	_, err := parser.Parse([]string{})
	assert.NoError(t, err)
	assert.Equal(t, []int{5, 2, 9}, cli.Slice)
}

func TestEnvarsEnvPrefix(t *testing.T) {
	type Anonymous struct {
		Slice []int `env:"NUMBERS"`
	}
	var cli struct {
		Anonymous `envprefix:"KONG_"`
	}
	parser := newEnvParser(t, &cli, envMap{"KONG_NUMBERS": "1,2,3"})

	_, err := parser.Parse([]string{})
	assert.NoError(t, err)
	assert.Equal(t, []int{1, 2, 3}, cli.Slice)
}

func TestEnvarsEnvPrefixMultiple(t *testing.T) {
	type Anonymous struct {
		Slice1 []int `env:"NUMBERS1_1,NUMBERS1_2"`
		Slice2 []int `env:"NUMBERS2_1,NUMBERS2_2"`
	}
	var cli struct {
		Anonymous `envprefix:"KONG_"`
	}
	parser := newEnvParser(t, &cli, envMap{"KONG_NUMBERS1_1": "1,2,3", "KONG_NUMBERS2_2": "5,6,7"})

	_, err := parser.Parse([]string{})
	assert.NoError(t, err)
	assert.Equal(t, []int{1, 2, 3}, cli.Slice1)
	assert.Equal(t, []int{5, 6, 7}, cli.Slice2)
}

func TestEnvarsNestedEnvPrefix(t *testing.T) {
	type NestedAnonymous struct {
		String string `env:"STRING"`
	}
	type Anonymous struct {
		NestedAnonymous `envprefix:"ANON_"`
	}
	var cli struct {
		Anonymous `envprefix:"KONG_"`
	}
	parser := newEnvParser(t, &cli, envMap{"KONG_ANON_STRING": "abc"})

	_, err := parser.Parse([]string{})
	assert.NoError(t, err)
	assert.Equal(t, "abc", cli.String)
}

func TestEnvarsEnvPrefixOnSubcommand(t *testing.T) {
	type CmdCLI struct {
		InnerFlag string `env:"INNER_FLAG"`
	}
	type TestCLI struct {
		TopFlag string `env:"TOP_FLAG"`
		Cmd     CmdCLI `cmd:"" envprefix:"CMD_"`
	}
	var cli struct {
		TestCLI `envprefix:"APP_"`
	}
	parser := newEnvParser(t, &cli, envMap{"APP_CMD_INNER_FLAG": "abc"})

	_, err := parser.Parse([]string{"cmd"})
	assert.NoError(t, err)
	assert.Equal(t, "abc", cli.Cmd.InnerFlag)
}

func TestEnvarsWithDefault(t *testing.T) {
	var cli struct {
		Flag string `env:"KONG_FLAG" default:"default"`
	}
	parser := newEnvParser(t, &cli, envMap{})

	_, err := parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, "default", cli.Flag)

	parser = newEnvParser(t, &cli, envMap{"KONG_FLAG": "moo"})
	_, err = parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, "moo", cli.Flag)
}

func TestEnvarResolverPreservesOptionalPositional(t *testing.T) {
	var cli struct {
		CertFile string `env:"KONG_CERT_FILE" optional:""`
		KeyFile  string `arg:"" env:"KONG_KEY_FILE" optional:""`
	}
	parser := newEnvParser(t, &cli, envMap{
		"KONG_CERT_FILE": "cert.pem",
		"KONG_KEY_FILE":  "key.pem",
	})

	_, err := parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, "cert.pem", cli.CertFile)
	assert.Equal(t, "key.pem", cli.KeyFile)

	_, err = parser.Parse([]string{"other-key.pem"})
	assert.NoError(t, err)
	assert.Equal(t, "other-key.pem", cli.KeyFile)
}

func TestEnvarResolverPreservesEmptyAndPriority(t *testing.T) {
	var cli struct {
		Flag string `env:"KONG_EMPTY,KONG_FALLBACK" default:"default"`
	}
	resolver := kong.ResolverFunc(func(_ *kong.Context, _ *kong.Path, flag *kong.Flag) (any, error) {
		if flag.Name == "flag" {
			return "configured", nil
		}
		return nil, nil
	})
	parser := newEnvParser(t, &cli, envMap{
		"KONG_EMPTY":    "",
		"KONG_FALLBACK": "fallback",
	})

	_, err := parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, "", cli.Flag)

	parser = mustNew(t, &cli, kong.Resolvers(resolver))
	ctx, err := parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, "configured", cli.Flag)
	assert.Equal(t, kong.Origin{Source: "resolver"}, ctx.Origin(valueFor(t, parser, &cli.Flag)))

	parser = mustNew(t, &cli, kong.ClearResolvers())
	_, err = parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, "default", cli.Flag)

	parser = mustNew(t, &cli, kong.ClearResolvers(), kong.Resolvers(kong.EnvResolver()))
	_, err = parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, "", cli.Flag)
}

func TestClearResolversDisablesEnvars(t *testing.T) {
	t.Run("required flag", func(t *testing.T) {
		var cli struct {
			Flag string `env:"KONG_CLEARED_FLAG" required:""`
		}
		parser := newEnvParser(t, &cli, envMap{"KONG_CLEARED_FLAG": "from-env"}, kong.ClearResolvers())
		_, err := parser.Parse(nil)
		assert.EqualError(t, err, "missing flags: --flag=STRING")
	})

	t.Run("required positional", func(t *testing.T) {
		var cli struct {
			Arg string `arg:"" env:"KONG_CLEARED_ARG"`
		}
		parser := newEnvParser(t, &cli, envMap{"KONG_CLEARED_ARG": "from-env"}, kong.ClearResolvers())
		_, err := parser.Parse(nil)
		assert.EqualError(t, err, "expected \"<arg>\"")
	})

	t.Run("invalid default", func(t *testing.T) {
		var cli struct {
			Flag string `env:"KONG_CLEARED_FILE" default:"missing-file" type:"existingfile"`
		}
		file := t.TempDir() + "/valid-file"
		assert.NoError(t, os.WriteFile(file, nil, 0o600))
		parser := newEnvParser(t, &cli, envMap{"KONG_CLEARED_FILE": file}, kong.ClearResolvers())
		_, err := parser.Parse(nil)
		assert.Error(t, err)
	})

	t.Run("hook", func(t *testing.T) {
		var cli struct {
			Field envOnlyAfterApply `env:"KONG_CLEARED_HOOK"`
		}
		parser := newEnvParser(t, &cli, envMap{"KONG_CLEARED_HOOK": "from-env"}, kong.ClearResolvers())
		_, err := parser.Parse(nil)
		assert.NoError(t, err)
		assert.False(t, cli.Field.called)
	})
}

func TestBeforeResolveSeesEnvironment(t *testing.T) {
	type CLI struct {
		Flag string `env:"KONG_PHASE_FLAG"`
		Arg  string `arg:"" optional:"" env:"KONG_PHASE_ARG"`
	}
	var cli, before CLI
	parser := newEnvParser(t, &cli, envMap{
		"KONG_PHASE_FLAG": "from-env",
		"KONG_PHASE_ARG":  "arg-from-env",
	},
		kong.WithBeforeResolve(func() error {
			before = cli
			return nil
		}))

	_, err := parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, CLI{Flag: "from-env", Arg: "arg-from-env"}, before)
	assert.Equal(t, before, cli)
}

type earlyResolverFunc struct{ kong.ResolverFunc }

func (earlyResolverFunc) ResolveDuringReset() bool { return true }

func TestEarlyResolverPrecedence(t *testing.T) {
	tests := []struct {
		name         string
		earlyLast    bool
		lateFromHook bool
		args         []string
		want         string
		decoded      []string
	}{
		{name: "EarlyWins", earlyLast: true, want: "early", decoded: []string{"early"}},
		{name: "LateWins", want: "late", decoded: []string{"early", "late"}},
		{name: "EarlyResolverAddedByHookRunsLate", lateFromHook: true, want: "late", decoded: []string{"early", "late"}},
		{name: "ArgvWins", args: []string{"--value=argv"}, want: "argv", decoded: []string{"argv", "early"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var cli struct {
				Value string `type:"track"`
			}
			var before string
			var decoded []string
			earlyCalls := 0
			early := earlyResolverFunc{func(_ *kong.Context, _ *kong.Path, flag *kong.Flag) (any, error) {
				if flag.Name != "value" {
					return nil, nil
				}
				earlyCalls++
				return "early", nil
			}}
			late := kong.ResolverFunc(func(_ *kong.Context, _ *kong.Path, flag *kong.Flag) (any, error) {
				if flag.Name != "value" {
					return nil, nil
				}
				assert.Equal(t, "early", before)
				return "late", nil
			})
			resolvers := []kong.Resolver{early, late}
			if test.earlyLast {
				resolvers = []kong.Resolver{late, early}
			}
			if test.lateFromHook {
				resolvers = []kong.Resolver{early}
			}
			parser := mustNew(t, &cli, kong.ClearResolvers(), kong.Resolvers(resolvers...),
				kong.WithBeforeResolve(func(ctx *kong.Context) error {
					before = cli.Value
					if test.lateFromHook {
						ctx.AddResolver(earlyResolverFunc{late})
					}
					return nil
				}),
				kong.NamedMapper("track", kong.MapperFunc(func(ctx *kong.DecodeContext, target reflect.Value) error {
					var value string
					if err := ctx.Scan.PopValueInto("string", &value); err != nil {
						return err
					}
					decoded = append(decoded, value)
					target.SetString(value)
					return nil
				})),
			)

			_, err := parser.Parse(test.args)
			assert.NoError(t, err)
			assert.Equal(t, "early", before)
			assert.Equal(t, test.want, cli.Value)
			assert.Equal(t, test.decoded, decoded)
			assert.Equal(t, 1, earlyCalls)
		})
	}
}

func TestEnvarResolverOverridesInvalidDefault(t *testing.T) {
	var cli struct {
		Flag string `env:"KONG_VALID_FILE" default:"missing-file" type:"existingfile"`
	}
	file := t.TempDir() + "/valid-file"
	assert.NoError(t, os.WriteFile(file, nil, 0o600))
	parser := newEnvParser(t, &cli, envMap{"KONG_VALID_FILE": file})

	_, err := parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, file, cli.Flag)
}

func TestEnvarResolverReportsDecodeError(t *testing.T) {
	var cli struct {
		Count int `env:"KONG_BAD_COUNT"`
	}
	parser := newEnvParser(t, &cli, envMap{"KONG_BAD_COUNT": "wrong"})

	_, err := parser.Parse(nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "(from env: KONG_BAD_COUNT)")

	config := writeConfig(t, `{"count": 42}`)
	parser = mustNew(t, &cli, kong.Configuration(kong.JSON, config))
	_, err = parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, 42, cli.Count)

	var positional struct {
		Count int `arg:"" env:"KONG_BAD_COUNT"`
	}
	parser = mustNew(t, &positional)
	_, err = parser.Parse(nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "(from env: KONG_BAD_COUNT)")
}

type enableDisable struct {
	enabled bool
}

func (ed *enableDisable) Decode(ctx *kong.DecodeContext) error {
	var v string
	err := ctx.Scan.PopValueInto("enable-disable", &v)
	if err != nil {
		return err
	}
	switch strings.ToLower(v) {
	case "enable", "true":
		ed.enabled = true
	case "disable", "false":
		ed.enabled = false
	default:
		return fmt.Errorf("enable-disable value should be 'enable' or 'disable' but was %q", v)
	}
	return nil
}

func TestEnvarsSharedBetweenCommands(t *testing.T) {
	// An envar must only be applied and validated on the selected command,
	// even when another command binds the same envar with incompatible
	// constraints.
	t.Run("enum and custom decoder", func(t *testing.T) {
		var cli struct {
			Cmd1 struct {
				Action string `required:"" env:"KONG_ACTION" enum:"freeze,defrost,remove"`
			} `cmd:""`
			Cmd2 struct {
				Action enableDisable `required:"" env:"KONG_ACTION"`
			} `cmd:""`
		}
		parser := mustNew(t, &cli)

		_, err := parser.Parse([]string{"cmd-1", "--action", "remove"})
		assert.NoError(t, err)
		assert.Equal(t, "remove", cli.Cmd1.Action)

		t.Setenv("KONG_ACTION", "remove")
		_, err = parser.Parse([]string{"cmd-1"})
		assert.NoError(t, err)
		assert.Equal(t, "remove", cli.Cmd1.Action)

		t.Setenv("KONG_ACTION", "enable")
		_, err = parser.Parse([]string{"cmd-2"})
		assert.NoError(t, err)
		assert.True(t, cli.Cmd2.Action.enabled)
	})
	t.Run("conflicting enums", func(t *testing.T) {
		var cli struct {
			Cmd1 struct {
				Action string `required:"" env:"KONG_ACTION" enum:"freeze,defrost,remove"`
			} `cmd:""`
			Cmd2 struct {
				Action string `required:"" env:"KONG_ACTION" enum:"enable,disable"`
			} `cmd:""`
		}
		parser := mustNew(t, &cli)

		_, err := parser.Parse([]string{"cmd-1", "--action", "remove"})
		assert.NoError(t, err)
		assert.Equal(t, "remove", cli.Cmd1.Action)

		t.Setenv("KONG_ACTION", "remove")
		_, err = parser.Parse([]string{"cmd-1"})
		assert.NoError(t, err)
		assert.Equal(t, "remove", cli.Cmd1.Action)

		t.Setenv("KONG_ACTION", "enable")
		_, err = parser.Parse([]string{"cmd-2"})
		assert.NoError(t, err)
		assert.Equal(t, "enable", cli.Cmd2.Action)
	})
}

func TestEnv(t *testing.T) {
	type Embed struct {
		Flag string
	}
	type Cli struct {
		One   Embed `prefix:"one-" embed:""`
		Two   Embed `prefix:"two." embed:""`
		Three Embed `prefix:"three_" embed:""`
		Four  Embed `prefix:"four_" embed:""`
		Five  bool
		Six   bool `env:"-"`
	}

	var cli Cli

	expected := Cli{
		One:   Embed{Flag: "one"},
		Two:   Embed{Flag: "two"},
		Three: Embed{Flag: "three"},
		Four:  Embed{Flag: "four"},
		Five:  true,
	}

	// With the prefix
	parser := newEnvParser(t, &cli, envMap{
		"KONG_ONE_FLAG":   "one",
		"KONG_TWO_FLAG":   "two",
		"KONG_THREE_FLAG": "three",
		"KONG_FOUR_FLAG":  "four",
		"KONG_FIVE":       "true",
		"KONG_SIX":        "true",
	}, kong.DefaultEnvars("KONG"))

	_, err := parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, expected, cli)

	// Without the prefix
	parser = newEnvParser(t, &cli, envMap{
		"ONE_FLAG":   "one",
		"TWO_FLAG":   "two",
		"THREE_FLAG": "three",
		"FOUR_FLAG":  "four",
		"FIVE":       "true",
		"SIX":        "true",
	}, kong.DefaultEnvars(""))

	_, err = parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, expected, cli)
}

func TestJSONBasic(t *testing.T) {
	type Embed struct {
		String string
	}

	var cli struct {
		String          string
		Slice           []int
		SliceWithCommas []string
		Bool            bool

		One Embed `prefix:"one." embed:""`
		Two Embed `prefix:"two." embed:""`
	}

	json := `{
		"string": "🍕",
		"slice": [5, 8],
		"bool": true,
		"sliceWithCommas": ["a,b", "c"],
		"one":{
			"string": "one value"
		},
		"two.string": "two value"
	}`

	r, err := kong.JSON(strings.NewReader(json))
	assert.NoError(t, err)

	parser := mustNew(t, &cli, kong.Resolvers(r))
	_, err = parser.Parse([]string{})
	assert.NoError(t, err)
	assert.Equal(t, "🍕", cli.String)
	assert.Equal(t, []int{5, 8}, cli.Slice)
	assert.Equal(t, []string{"a,b", "c"}, cli.SliceWithCommas)
	assert.Equal(t, "one value", cli.One.String)
	assert.Equal(t, "two value", cli.Two.String)
	assert.True(t, cli.Bool)
}

func TestJSONResolvesPositional(t *testing.T) {
	var cli struct {
		Run struct {
			Name string `arg:"" env:"KONG_JSON_NAME"`
		} `cmd:""`
	}
	t.Setenv("KONG_JSON_NAME", "environment")
	resolver, err := kong.JSON(strings.NewReader(`{"name":"configuration"}`))
	assert.NoError(t, err)
	parser := mustNew(t, &cli, kong.Resolvers(resolver))

	ctx, err := parser.Parse([]string{"run"})
	assert.NoError(t, err)
	assert.Equal(t, "configuration", cli.Run.Name)
	assert.Equal(t, kong.Origin{Source: "json", Location: "1:2 at key name"}, ctx.Origin(valueFor(t, parser, &cli.Run.Name)))

	_, err = parser.Parse([]string{"run", "command-line"})
	assert.NoError(t, err)
	assert.Equal(t, "command-line", cli.Run.Name)
}

type testUppercaseMapper struct{}

func (testUppercaseMapper) Decode(ctx *kong.DecodeContext, target reflect.Value) error {
	var value string
	err := ctx.Scan.PopValueInto("lowercase", &value)
	if err != nil {
		return err
	}
	target.SetString(strings.ToUpper(value))
	return nil
}

func TestResolversWithMappers(t *testing.T) {
	var cli struct {
		Flag string `env:"KONG_MOO" type:"upper"`
	}

	t.Setenv("KONG_MOO", "meow")

	parser := newEnvParser(t, &cli,
		envMap{"KONG_MOO": "meow"},
		kong.NamedMapper("upper", testUppercaseMapper{}),
	)
	_, err := parser.Parse([]string{})
	assert.NoError(t, err)
	assert.Equal(t, "MEOW", cli.Flag)
}

func TestResolverWithBool(t *testing.T) {
	var cli struct {
		Bool bool
	}

	var resolver kong.ResolverFunc = func(context *kong.Context, parent *kong.Path, flag *kong.Flag) (any, error) {
		if flag.Name == "bool" {
			return true, nil
		}
		return nil, nil
	}

	p := mustNew(t, &cli, kong.Resolvers(resolver))

	_, err := p.Parse(nil)
	assert.NoError(t, err)
	assert.True(t, cli.Bool)
}

func TestResolverWithFloatFromInt(t *testing.T) {
	var cli struct {
		Rate float64
	}

	var resolver kong.ResolverFunc = func(context *kong.Context, parent *kong.Path, flag *kong.Flag) (any, error) {
		if flag.Name == "rate" {
			return 5, nil
		}
		return nil, nil
	}

	p := mustNew(t, &cli, kong.Resolvers(resolver))

	_, err := p.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, 5.0, cli.Rate)
}

func TestLastResolverWins(t *testing.T) {
	var cli struct {
		Int []int
	}

	var first kong.ResolverFunc = func(context *kong.Context, parent *kong.Path, flag *kong.Flag) (any, error) {
		if flag.Name == "int" {
			return 1, nil
		}
		return nil, nil
	}

	var second kong.ResolverFunc = func(context *kong.Context, parent *kong.Path, flag *kong.Flag) (any, error) {
		if flag.Name == "int" {
			return 2, nil
		}
		return nil, nil
	}

	p := mustNew(t, &cli, kong.Resolvers(first, second))
	_, err := p.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, []int{2}, cli.Int)
}

type countPositionalResolver struct {
	kong.ResolverFunc
	value  string
	origin kong.Origin
}

func (r *countPositionalResolver) ResolvePositional(_ *kong.Context, _ *kong.Path, positional *kong.Positional) (any, kong.Origin, error) {
	if positional.Name != "count" {
		return nil, kong.Origin{}, nil
	}
	return r.value, r.origin, nil
}

func TestPositionalResolverOrigin(t *testing.T) {
	var cli struct {
		Count int `arg:""`
	}
	resolver := &countPositionalResolver{
		ResolverFunc: func(*kong.Context, *kong.Path, *kong.Flag) (any, error) { return nil, nil },
		value:        "12",
	}
	parser := mustNew(t, &cli, kong.Resolvers(resolver))

	ctx, err := parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, 12, cli.Count)
	assert.Equal(t, kong.Origin{Source: "resolver"}, ctx.Origin(valueFor(t, parser, &cli.Count)))

	resolver.value = "invalid"
	resolver.origin = kong.Origin{Source: "vault", Location: "secret/app#count"}
	_, err = parser.Parse(nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "(from vault: secret/app#count)")
}

func TestResolverSatisfiesRequired(t *testing.T) {
	var cli struct {
		Int int `required`
	}
	var resolver kong.ResolverFunc = func(context *kong.Context, parent *kong.Path, flag *kong.Flag) (any, error) {
		if flag.Name == "int" {
			return 1, nil
		}
		return nil, nil
	}
	_, err := mustNew(t, &cli, kong.Resolvers(resolver)).Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, 1, cli.Int)
}

func TestResolverTriggersHooks(t *testing.T) {
	ctx := &hookContext{}

	var cli struct {
		Flag hookValue
	}

	var first kong.ResolverFunc = func(context *kong.Context, parent *kong.Path, flag *kong.Flag) (any, error) {
		if flag.Name == "flag" {
			return "one", nil
		}
		return nil, nil
	}

	_, err := mustNew(t, &cli, kong.Bind(ctx), kong.Resolvers(first)).Parse(nil)
	assert.NoError(t, err)

	assert.Equal(t, "one", string(cli.Flag))
	assert.Equal(t, []string{"before:", "after:one"}, ctx.values)
}

type validatingResolver struct {
	err error
}

func (v *validatingResolver) Validate(app *kong.Application) error { return v.err }
func (v *validatingResolver) Resolve(context *kong.Context, parent *kong.Path, flag *kong.Flag) (any, error) {
	return nil, nil
}

func TestValidatingResolverErrors(t *testing.T) {
	resolver := &validatingResolver{err: errors.New("invalid")}
	var cli struct{}
	_, err := mustNew(t, &cli, kong.Resolvers(resolver)).Parse(nil)
	assert.EqualError(t, err, "invalid")
}

func TestJSONIntegerPrecision(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		signed      int64
		unsigned    uint64
	}{
		{"signed and unsigned", `{"signed":9007199254740993,"unsigned":9007199254740995}`, 9007199254740993, 9007199254740995},
		{"max widths", `{"signed":9223372036854775807,"unsigned":18446744073709551615}`, 9223372036854775807, 18446744073709551615},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cli struct {
				Signed   int64
				Unsigned uint64
			}
			r, err := kong.JSON(strings.NewReader(tc.input))
			if err != nil {
				t.Fatal(err)
			}
			parser := mustNew(t, &cli, kong.Resolvers(r))
			if _, err := parser.Parse(nil); err != nil {
				t.Fatal(err)
			}
			if cli.Signed != tc.signed || cli.Unsigned != tc.unsigned {
				t.Fatalf("got %d and %d; want %d and %d", cli.Signed, cli.Unsigned, tc.signed, tc.unsigned)
			}
		})
	}
}

func TestJSONIntegerPrecisionInCollections(t *testing.T) {
	var cli struct {
		IDs   []int64 `name:"ids"`
		Sizes map[string]uint64
		Scale float64
		Count int
	}
	r, err := kong.JSON(strings.NewReader(`{
		"ids":[-9007199254740993,12],
		"sizes":{"large":18446744073709551615,"small":12},
		"scale":9007199254740993,
		"count":2.5e1
	}`))
	assert.NoError(t, err)
	parser := mustNew(t, &cli, kong.Resolvers(r))
	_, err = parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, []int64{-9007199254740993, 12}, cli.IDs)
	assert.Equal(t, map[string]uint64{"large": 18446744073709551615, "small": 12}, cli.Sizes)
	assert.Equal(t, float64(9007199254740992), cli.Scale)
	assert.Equal(t, 25, cli.Count)
}

func TestJSONIntegerPrecisionRejectsUnderflow(t *testing.T) {
	var cli struct {
		Value int64
	}
	r, err := kong.JSON(strings.NewReader(`{"value":-9223372036854775809}`))
	assert.NoError(t, err)
	parser := mustNew(t, &cli, kong.Resolvers(r))
	_, err = parser.Parse(nil)
	assert.Error(t, err)
}
