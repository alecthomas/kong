package kong

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestConfigFlag(t *testing.T) {
	dir := t.TempDir()
	cliConfig := filepath.Join(dir, "cli.json")
	envConfig := filepath.Join(dir, "env.json")
	assert.NoError(t, os.WriteFile(cliConfig, []byte(`{"flag": "from-cli"}`), 0o600))
	assert.NoError(t, os.WriteFile(envConfig, []byte(`{"flag": "from-env"}`), 0o600))
	t.Setenv("KONG_CONFIG_FLAG_PATH", envConfig)

	type CLI struct {
		Config ConfigFlag `env:"KONG_CONFIG_FLAG_PATH"`
		Flag   string
	}
	tests := []struct {
		name    string
		args    []string
		options []Option
		want    CLI
	}{
		{name: "Environment", want: CLI{Config: ConfigFlag(envConfig), Flag: "from-env"}},
		{name: "ArgvOverridesEnvironment", args: []string{"--config", cliConfig}, want: CLI{Config: ConfigFlag(cliConfig), Flag: "from-cli"}},
		{name: "EnvironmentDisabled", options: []Option{ClearResolvers()}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var cli CLI
			parser := Must(&cli, append([]Option{Configuration(JSON)}, test.options...)...)
			_, err := parser.Parse(test.args)
			assert.NoError(t, err)
			assert.Equal(t, test.want, cli)
		})
	}

	t.Run("EnvironmentOverridesDefault", func(t *testing.T) {
		var cli struct {
			Config ConfigFlag `env:"KONG_CONFIG_FLAG_PATH" default:"${config}"`
			Flag   string
		}
		parser := Must(&cli, Configuration(JSON), Vars{"config": cliConfig})
		_, err := parser.Parse(nil)
		assert.NoError(t, err)
		assert.Equal(t, CLI{Config: ConfigFlag(envConfig), Flag: "from-env"}, CLI{Config: cli.Config, Flag: cli.Flag})
	})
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

func TestVersionFlagFalse(t *testing.T) {
	for _, test := range []struct {
		name    string
		args    []string
		printed bool
	}{
		{name: "Explicit", args: []string{"--version"}, printed: true},
		{name: "ExplicitTrue", args: []string{"--version=true"}, printed: true},
		{name: "ExplicitFalse", args: []string{"--version=false"}},
		{name: "ExplicitZero", args: []string{"--version=0"}},
		{name: "Negated", args: []string{"--no-version"}},
		{name: "DefaultFalse", args: []string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var cli struct {
				Version VersionFlag `negatable:"" default:"false"`
			}
			out := &strings.Builder{}
			var exits []int
			parser := Must(&cli, Vars{"version": "1.2.3"}, Writers(out, out), Exit(func(code int) {
				exits = append(exits, code)
			}))
			_, err := parser.Parse(test.args)
			assert.NoError(t, err)
			if test.printed {
				assert.Equal(t, "1.2.3\n", out.String())
				assert.Equal(t, []int{0}, exits)
			} else {
				assert.Equal(t, "", out.String())
				assert.Equal(t, 0, len(exits))
				assert.False(t, bool(cli.Version))
			}
		})
	}
}

func TestVersionFlagFromEnvironment(t *testing.T) {
	for _, test := range []struct {
		name  string
		value string
		valid bool
	}{
		{name: "Disabled", value: "false", valid: true},
		{name: "Enabled", value: "true", valid: true},
		{name: "Invalid", value: "not-a-bool"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var cli struct {
				Version VersionFlag `env:"KONG_VERSION_FLAG"`
			}
			t.Setenv("KONG_VERSION_FLAG", test.value)
			out := &strings.Builder{}
			var exits []int
			parser := Must(&cli, Vars{"version": "1.2.3"}, Writers(out, out), Exit(func(code int) {
				exits = append(exits, code)
			}))
			_, err := parser.Parse(nil)
			if test.valid {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
			assert.Equal(t, "", out.String())
			assert.Equal(t, 0, len(exits))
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
