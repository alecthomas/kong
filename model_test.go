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

func TestSummaryPassthroughCommand(t *testing.T) {
	t.Run("InheritedOptionalFlag", func(t *testing.T) {
		var cli struct {
			Flag    string
			Command struct {
				Args []string `arg:"" optional:""`
			} `cmd:"" passthrough:""`
		}
		k, err := kong.New(&cli)
		assert.NoError(t, err)
		cmd := k.Model.Node.Children[0]
		assert.Equal(t, "[flags] command [<args> ...]", cmd.Summary())
	})

	t.Run("InheritedRequiredAndOptionalFlags", func(t *testing.T) {
		var cli struct {
			Req     string `required:""`
			Flag    string
			Command struct {
				Args []string `arg:"" optional:""`
			} `cmd:"" passthrough:""`
		}
		k, err := kong.New(&cli)
		assert.NoError(t, err)
		cmd := k.Model.Node.Children[0]
		assert.Equal(t, "--req=STRING [flags] command [<args> ...]", cmd.Summary())
	})

	t.Run("NoFlags", func(t *testing.T) {
		var cli struct {
			Command struct {
				Args []string `arg:"" optional:""`
			} `cmd:"" passthrough:""`
		}
		k, err := kong.New(&cli)
		assert.NoError(t, err)
		cmd := k.Model.Node.Children[0]
		assert.Equal(t, "command [<args> ...]", cmd.Summary())
	})

	t.Run("NestedWithGrandparentFlag", func(t *testing.T) {
		var cli struct {
			Global string
			Parent struct {
				Command struct {
					Args []string `arg:"" optional:""`
				} `cmd:"" passthrough:""`
			} `cmd:""`
		}
		k, err := kong.New(&cli)
		assert.NoError(t, err)
		cmd := k.Model.Node.Children[0].Children[0]
		assert.Equal(t, "parent [flags] command [<args> ...]", cmd.Summary())
	})

	t.Run("NestedWithRequiredAndAlias", func(t *testing.T) {
		var cli struct {
			Global string
			Parent struct {
				Req     string `required:""`
				Command struct {
					Args []string `arg:"" optional:""`
				} `cmd:"" aliases:"c" passthrough:""`
			} `cmd:""`
		}
		k, err := kong.New(&cli)
		assert.NoError(t, err)
		cmd := k.Model.Node.Children[0].Children[0]
		assert.Equal(t, "parent --req=STRING [flags] command (c) [<args> ...]", cmd.Summary())
	})
}

func TestSummaryPassthroughArg(t *testing.T) {
	t.Run("RootArg", func(t *testing.T) {
		var cli struct {
			Flag string
			Args []string `arg:"" optional:"" passthrough:""`
		}
		k, err := kong.New(&cli)
		assert.NoError(t, err)
		assert.Equal(t, " [flags] [<args> ...]", k.Model.Node.Summary())
	})

	t.Run("CommandWithPrecedingArg", func(t *testing.T) {
		var cli struct {
			Flag string
			Run  struct {
				Local  string
				Target string   `arg:""`
				Args   []string `arg:"" optional:"" passthrough:"partial"`
			} `cmd:""`
		}
		k, err := kong.New(&cli)
		assert.NoError(t, err)
		cmd := k.Model.Node.Children[0]
		assert.Equal(t, "run [flags] <target> [<args> ...]", cmd.Summary())
	})
}
