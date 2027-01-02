package kong_test

import (
	"bytes"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/alecthomas/kong"
)

func TestModelApplicationCommands(t *testing.T) {
	var cli struct {
		One struct {
			Two struct {
			} `kong:"cmd"`
			Three struct {
				Four struct {
					Four string `kong:"arg"`
				} `kong:"arg"`
			} `kong:"cmd"`
		} `kong:"cmd"`
	}
	p := mustNew(t, &cli)
	actual := []string{}
	for _, cmd := range p.Model.Leaves(false) {
		actual = append(actual, cmd.Path())
	}
	assert.Equal(t, []string{"one two", "one three <four>"}, actual)
}

func TestFlagString(t *testing.T) {
	var cli struct {
		String                  string
		DefaultInt              int    `default:"42"`
		DefaultStr              string `default:"hello"`
		Placeholder             string `placeholder:"world"`
		DefaultPlaceholder      string `default:"hello" placeholder:"world"`
		SliceSep                []string
		SliceNoSep              []string `sep:"none"`
		SliceDefault            []string `default:"hello"`
		SlicePlaceholder        []string `placeholder:"world"`
		SliceDefaultPlaceholder []string `default:"hello" placeholder:"world"`
		MapSep                  map[string]string
		MapNoSep                map[string]string `mapsep:"none"`
		MapDefault              map[string]string `mapsep:"none" default:"hello"`
		MapPlaceholder          map[string]string `mapsep:"none" placeholder:"world"`
		Counter                 int               `type:"counter"`
	}
	tests := map[string]string{
		"help":                      "-h, --help",
		"string":                    "--string=STRING",
		"default-int":               "--default-int=42",
		"default-str":               `--default-str="hello"`,
		"placeholder":               "--placeholder=world",
		"default-placeholder":       "--default-placeholder=world",
		"slice-sep":                 "--slice-sep=SLICE-SEP,...",
		"slice-no-sep":              "--slice-no-sep=SLICE-NO-SEP",
		"slice-default":             "--slice-default=hello,...",
		"slice-placeholder":         "--slice-placeholder=world,...",
		"slice-default-placeholder": "--slice-default-placeholder=world,...",
		"map-sep":                   "--map-sep=KEY=VALUE;...",
		"map-no-sep":                "--map-no-sep=KEY=VALUE",
		"map-default":               "--map-default=hello",
		"map-placeholder":           "--map-placeholder=world",
		"counter":                   "--counter",
	}

	p := mustNew(t, &cli)
	for _, flag := range p.Model.Flags {
		want, ok := tests[flag.Name]
		assert.True(t, ok, "unknown flag name: %s", flag.Name)
		assert.Equal(t, want, flag.String())
	}
}

func TestIgnoreHelpInUsage(t *testing.T) {
	var cli struct {
		One string `required:""`
	}

	k := mustNew(t, &cli)
	w := &bytes.Buffer{}
	k.Stdout = w
	k.Exit = func(code int) {}
	_, err := k.Parse([]string{"--help"})
	assert.Error(t, err)
	assert.Equal(t, `Usage: test --one=STRING

Flags:
  -h, --help          Show context-sensitive help.
      --one=STRING
`, w.String())
}

func TestSummaryInheritedAncestorFlags(t *testing.T) {
	var cli struct {
		Verbose bool `help:"Enable verbose logging."`
		Parent  struct {
			Child struct{} `cmd:"" help:"Leaf command."`
		} `cmd:"" help:"Parent command."`
	}

	k := mustNew(t, &cli)
	leaves := k.Model.Leaves(true)
	assert.Equal(t, 1, len(leaves))
	assert.Equal(t, "parent child [flags]", leaves[0].Summary())

	w := &bytes.Buffer{}
	k.Stdout = w
	k.Exit = func(code int) {}
	_, err := k.Parse([]string{"parent", "child", "--help"})
	assert.NoError(t, err)
	assert.Equal(t, `Usage: test parent child [flags]

Leaf command.

Flags:
  -h, --help       Show context-sensitive help.
      --verbose    Enable verbose logging.
`, w.String())
}

func TestSummaryHiddenOptionalFlag(t *testing.T) {
	var cli struct {
		One    string `required:""`
		Secret string `hidden:""`
		Sub    struct {
			Leaf struct{} `cmd:""`
		} `cmd:""`
	}

	k := mustNew(t, &cli)
	assert.Equal(t, " --one=STRING <command>", k.Model.Summary())

	leaves := k.Model.Leaves(true)
	assert.Equal(t, 1, len(leaves))
	assert.Equal(t, "sub leaf --one=STRING", leaves[0].Summary())
}

func TestSummaryDoesNotMutateFlagsBackingArray(t *testing.T) {
	var cli struct {
		Root string
		Sub  struct {
			A string `required:""`
			B string `required:""`
			C string `required:""`
		} `cmd:""`
	}

	k := mustNew(t, &cli, kong.NoDefaultHelp())
	sub := k.Model.Children[0]
	assert.True(t, cap(sub.Flags) > len(sub.Flags), "expected spare capacity in sub.Flags")

	spareIdx := len(sub.Flags)
	assert.True(t, sub.Flags[:cap(sub.Flags)][spareIdx] == nil)

	assert.Equal(t, "sub --a=STRING --b=STRING --c=STRING [flags]", sub.Summary())
	assert.True(t, sub.Flags[:cap(sub.Flags)][spareIdx] == nil, "Summary mutated spare capacity of sub.Flags")
}
