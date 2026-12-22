package kong

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestParseHandlingBadBuild(t *testing.T) {
	var cli struct {
		Enabled bool `kong:"fail='"`
	}

	args := os.Args
	defer func() {
		os.Args = args
	}()

	os.Args = []string{os.Args[0], "hi"}

	defer func() {
		if r := recover(); r != nil {
			assert.Equal(t, "fail=' is not quoted properly", r.(error).Error()) //nolint
		}
	}()

	Parse(&cli, Exit(func(_ int) { panic("exiting") }))

	t.Fatal("we were expecting a panic")
}

type argv0CLI struct {
	Verbose bool
	Serve   struct {
		Port int
	} `cmd:"" default:"withargs"`
	Relay struct {
		Port int
	} `cmd:"" aliases:"strelaysrv,serve"`
}

func TestParseArgv0AsFirstCommand(t *testing.T) {
	for _, tc := range []struct {
		name  string
		argv0 string
		args  []string
		optIn bool
		want  string
	}{
		{name: "opt out", argv0: "relay", want: "serve"},
		{name: "canonical command", argv0: "relay", optIn: true, want: "relay"},
		{name: "alias", argv0: "strelaysrv", optIn: true, args: []string{"--port", "1234", "--verbose"}, want: "relay"},
		{name: "command takes precedence over alias", argv0: "serve", optIn: true, want: "serve"},
		{name: "unmatched basename", argv0: "tool", optIn: true, want: "serve"},
		{name: "no extension stripping", argv0: "relay.exe", optIn: true, want: "serve"},
		{name: "explicit command after unmatched basename", argv0: "tool", optIn: true, args: []string{"--verbose", "relay"}, want: "relay"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			argv := append([]string{filepath.Join("bin", tc.argv0)}, tc.args...)
			// Include a guard to detect writes past the end of the process arguments.
			backing := append(append([]string(nil), argv...), "guard")
			original := os.Args
			t.Cleanup(func() { os.Args = original })
			os.Args = backing[:len(argv)]

			var cli argv0CLI
			opts := []Option{Name("serve"), Exit(func(code int) {
				t.Fatalf("unexpected parser exit %d", code)
			})}
			if tc.optIn {
				opts = append(opts, Argv0AsFirstCommand())
			}
			ctx := Parse(&cli, opts...)
			assert.Equal(t, tc.want, ctx.Selected().Name)
			assert.Equal(t, "serve", ctx.Model.Name)
			assert.Equal(t, argv, os.Args)
			assert.Equal(t, "guard", backing[len(argv)])
			if tc.name == "alias" {
				assert.Equal(t, 1234, cli.Relay.Port)
				assert.True(t, cli.Verbose)
			}
		})
	}
}

func TestArgv0AsFirstCommandLeavesExplicitArgsAlone(t *testing.T) {
	original := os.Args
	t.Cleanup(func() { os.Args = original })
	os.Args = []string{"strelaysrv"}

	var cli argv0CLI
	parser, err := New(&cli, Argv0AsFirstCommand())
	assert.NoError(t, err)

	ctx, err := parser.Parse([]string{"serve"})
	assert.NoError(t, err)
	assert.Equal(t, "serve", ctx.Selected().Name)

	ctx, err = Trace(parser, []string{"serve"})
	assert.NoError(t, err)
	assert.NoError(t, ctx.Error)
	assert.Equal(t, "serve", ctx.Selected().Name)
}

func TestParseArgv0AsFirstCommandHelp(t *testing.T) {
	original := os.Args
	t.Cleanup(func() { os.Args = original })
	os.Args = []string{"strelaysrv", "--help"}

	var cli argv0CLI
	var output bytes.Buffer
	code := -1
	assert.Panics(t, func() {
		Parse(&cli, Argv0AsFirstCommand(), Name("tool"), Writers(&output, &output), Exit(func(status int) {
			code = status
			panic("exit")
		}))
	})
	assert.Zero(t, code)
	assert.Contains(t, output.String(), "Usage: tool relay")
}
