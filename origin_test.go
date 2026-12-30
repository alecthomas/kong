package kong_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/alecthomas/kong"
)

// valueFor returns the grammar Value whose target is the field at ptr.
func valueFor(t *testing.T, k *kong.Kong, ptr any) *kong.Value {
	t.Helper()
	var found *kong.Value
	_ = kong.Visit(k.Model, func(node kong.Visitable, next kong.Next) error {
		if value, ok := node.(*kong.Value); ok && value.Target.CanAddr() && value.Target.Addr().Interface() == ptr {
			found = value
		}
		return next(nil)
	})
	assert.NotZero(t, found, "no value for field")
	return found
}

func commandLine(location string) kong.Origin {
	return kong.Origin{Source: "command-line", Location: location}
}

func jsonOrigin(location string) kong.Origin {
	return kong.Origin{Source: "json", Location: location}
}

func TestOriginCommandLineFlags(t *testing.T) {
	type CLI struct {
		Port    int    `short:"p" aliases:"listen,l"`
		Verbose bool   `short:"v" negatable:""`
		Name    string `arg:"" optional:""`
	}
	tests := []struct {
		name string
		args []string
		port kong.Origin
	}{
		{"LongSplit", []string{"--port", "1"}, commandLine("--port at argument 1")},
		{"LongJoined", []string{"--port=1"}, commandLine("--port at argument 1")},
		{"ShortSplit", []string{"-p", "1"}, commandLine("-p at argument 1")},
		{"ShortJoined", []string{"-p1"}, commandLine("-p at argument 1")},
		{"ShortCombined", []string{"name", "-vp1"}, commandLine("-p at argument 2")},
		{"LongAlias", []string{"name", "--listen=1"}, commandLine("--listen at argument 2")},
		{"ShortAlias", []string{"-v", "-l", "1"}, commandLine("-l at argument 2")},
		{"LastOccurrenceWins", []string{"--port=1", "-p", "2"}, commandLine("-p at argument 2")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var cli CLI
			k := mustNew(t, &cli)
			ctx, err := k.Parse(test.args)
			assert.NoError(t, err)
			assert.Equal(t, test.port, ctx.Origin(valueFor(t, k, &cli.Port)))
			assert.Equal(t, []kong.Origin{test.port}, ctx.Origins(valueFor(t, k, &cli.Port)))
		})
	}
}

func TestOriginNegatedFlag(t *testing.T) {
	var cli struct {
		Verbose bool `default:"true" negatable:""`
	}
	k := mustNew(t, &cli)
	ctx, err := k.Parse([]string{"--no-verbose"})
	assert.NoError(t, err)
	assert.False(t, cli.Verbose)
	assert.Equal(t, commandLine("--no-verbose at argument 1"), ctx.Origin(valueFor(t, k, &cli.Verbose)))
}

func TestOriginPositionals(t *testing.T) {
	var cli struct {
		Flag  string
		One   string   `arg:""`
		Files []string `arg:"" optional:""`
	}
	k := mustNew(t, &cli)
	ctx, err := k.Parse([]string{"--flag=x", "one", "--", "-a", "b"})
	assert.NoError(t, err)
	assert.Equal(t, []kong.Origin{commandLine("argument 2")}, ctx.Origins(valueFor(t, k, &cli.One)))
	assert.Equal(t, []kong.Origin{commandLine("argument 4"), commandLine("argument 5")}, ctx.Origins(valueFor(t, k, &cli.Files)))
}

func TestOriginPassthroughPositional(t *testing.T) {
	var cli struct {
		Cmd  string   `arg:""`
		Args []string `arg:"" passthrough:""`
	}
	k := mustNew(t, &cli)
	ctx, err := k.Parse([]string{"ls", "-l", "--all"})
	assert.NoError(t, err)
	assert.Equal(t, []string{"-l", "--all"}, cli.Args)
	assert.Equal(t, []kong.Origin{commandLine("argument 2"), commandLine("argument 3")}, ctx.Origins(valueFor(t, k, &cli.Args)))
}

func TestOriginBranchingArgument(t *testing.T) {
	var cli struct {
		User struct {
			ID struct {
				ID     int      `arg:""`
				Delete struct{} `cmd:""`
			} `arg:""`
		} `cmd:""`
	}
	k := mustNew(t, &cli)
	ctx, err := k.Parse([]string{"user", "10", "delete"})
	assert.NoError(t, err)
	assert.Equal(t, commandLine("argument 2"), ctx.Origin(valueFor(t, k, &cli.User.ID.ID)))
}

func TestOriginEnv(t *testing.T) {
	var cli struct {
		Port int    `env:"APP_PORT_PRIMARY,APP_PORT"`
		Name string `env:"APP_NAME"`
	}
	t.Setenv("APP_PORT", "0")
	t.Setenv("APP_NAME", "")
	k := mustNew(t, &cli)
	ctx, err := k.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, kong.Origin{Source: "env", Location: "APP_PORT"}, ctx.Origin(valueFor(t, k, &cli.Port)))
	assert.Equal(t, kong.Origin{Source: "env", Location: "APP_NAME"}, ctx.Origin(valueFor(t, k, &cli.Name)))
}

func TestOriginExplicitZeroVersusAbsent(t *testing.T) {
	type CLI struct {
		Count   int
		Enabled bool
		Name    string
		Level   int `default:"3"`
	}

	var absent CLI
	k := mustNew(t, &absent)
	ctx, err := k.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, kong.Origin{}, ctx.Origin(valueFor(t, k, &absent.Count)))
	assert.Equal(t, nil, ctx.Origins(valueFor(t, k, &absent.Count)))
	assert.Equal(t, kong.Origin{}, ctx.Origin(valueFor(t, k, &absent.Enabled)))
	assert.Equal(t, kong.Origin{}, ctx.Origin(valueFor(t, k, &absent.Name)))
	assert.Equal(t, kong.Origin{Source: "default"}, ctx.Origin(valueFor(t, k, &absent.Level)))

	var explicit CLI
	k = mustNew(t, &explicit)
	ctx, err = k.Parse([]string{"--count=0", "--enabled=false", "--name=", "--level=0"})
	assert.NoError(t, err)
	assert.Equal(t, commandLine("--count at argument 1"), ctx.Origin(valueFor(t, k, &explicit.Count)))
	assert.Equal(t, commandLine("--enabled at argument 2"), ctx.Origin(valueFor(t, k, &explicit.Enabled)))
	assert.Equal(t, commandLine("--name at argument 3"), ctx.Origin(valueFor(t, k, &explicit.Name)))
	assert.Equal(t, commandLine("--level at argument 4"), ctx.Origin(valueFor(t, k, &explicit.Level)))
}

func TestOriginApplyDefaults(t *testing.T) {
	var cli struct {
		Preset string
		Level  int `default:"3"`
		Unset  string
	}
	cli.Preset = "existing"
	k := mustNew(t, &cli)
	ctx, err := kong.Trace(k, nil)
	assert.NoError(t, err)
	assert.NoError(t, ctx.ApplyDefaults())
	assert.Equal(t, kong.Origin{Source: "existing"}, ctx.Origin(valueFor(t, k, &cli.Preset)))
	assert.Equal(t, kong.Origin{Source: "default"}, ctx.Origin(valueFor(t, k, &cli.Level)))
	assert.Equal(t, kong.Origin{}, ctx.Origin(valueFor(t, k, &cli.Unset)))
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.json")
	assert.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestOriginConfigFile(t *testing.T) {
	var cli struct {
		Server struct {
			Port int
		} `embed:"" prefix:"server."`
		LogLevel string
		Ignored  string
	}
	path := writeConfig(t, `{
  "logLevel": "warn",
  "server": {
    "other": [{"port": 1}],
    "port": 8080
  }
}`)
	k := mustNew(t, &cli, kong.Configuration(kong.JSON, path))
	ctx, err := k.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, 8080, cli.Server.Port)
	port := ctx.Origin(valueFor(t, k, &cli.Server.Port))
	assert.Equal(t, jsonOrigin(path+":5:5 at key server.port"), port)
	assert.Equal(t, "json: "+path+":5:5 at key server.port", port.String())
	assert.Equal(t, jsonOrigin(path+":2:3 at key logLevel"), ctx.Origin(valueFor(t, k, &cli.LogLevel)))
	assert.Equal(t, kong.Origin{}, ctx.Origin(valueFor(t, k, &cli.Ignored)))
}

func TestOriginConfigDuplicateKeyReportsWinner(t *testing.T) {
	var cli struct {
		Port int
	}
	path := writeConfig(t, `{"port": 1,
	"port": 2}`)
	k := mustNew(t, &cli, kong.Configuration(kong.JSON, path))
	ctx, err := k.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, 2, cli.Port)
	assert.Equal(t, jsonOrigin(path+":2:2 at key port"), ctx.Origin(valueFor(t, k, &cli.Port)))
}

func TestOriginConfigDecodeError(t *testing.T) {
	var cli struct {
		Port int
	}
	path := writeConfig(t, `{"port": "eighty"}`)
	k := mustNew(t, &cli, kong.Configuration(kong.JSON, path))
	_, err := k.Parse(nil)
	assert.EqualError(t, err, `--port: expected a valid 64 bit int but got "eighty" (from json: `+path+`:1:2 at key port)`)
}

func TestOriginPrecedence(t *testing.T) {
	type CLI struct {
		Port int `env:"APP_PORT"`
	}
	path := writeConfig(t, `{"port": 2}`)
	tests := []struct {
		name   string
		args   []string
		env    bool
		config bool
		want   kong.Origin
	}{
		{"EnvOnly", nil, true, false, kong.Origin{Source: "env", Location: "APP_PORT"}},
		{"ConfigOverEnv", nil, true, true, jsonOrigin(path + ":1:2 at key port")},
		{"CommandLineOverAll", []string{"--port=3"}, true, true, commandLine("--port at argument 1")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.env {
				t.Setenv("APP_PORT", "1")
			}
			options := []kong.Option{}
			if test.config {
				options = append(options, kong.Configuration(kong.JSON, path))
			}
			var cli CLI
			k := mustNew(t, &cli, options...)
			ctx, err := k.Parse(test.args)
			assert.NoError(t, err)
			assert.Equal(t, test.want, ctx.Origin(valueFor(t, k, &cli.Port)))
		})
	}
}

func TestOriginLastResolverWins(t *testing.T) {
	var cli struct {
		Port int
	}
	first, err := kong.JSON(strings.NewReader(`{"port": 1}`))
	assert.NoError(t, err)
	second, err := kong.JSON(strings.NewReader(`{"other": 0, "port": 2}`))
	assert.NoError(t, err)
	k := mustNew(t, &cli, kong.Resolvers(first, second))
	ctx, err := k.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, 2, cli.Port)
	// The file name is unknown because the reader has no name.
	assert.Equal(t, jsonOrigin("1:14 at key port"), ctx.Origin(valueFor(t, k, &cli.Port)))
}

func TestOriginCumulative(t *testing.T) {
	var cli struct {
		Tags      []string          `short:"t"`
		Labels    map[string]string `short:"l"`
		Verbosity int               `short:"v" type:"counter"`
	}
	k := mustNew(t, &cli)
	ctx, err := k.Parse([]string{"--tags=a,b", "-vvv", "-t", "c", "-l", "x=1", "-v", "--labels=y=2"})
	assert.NoError(t, err)
	assert.Equal(t, []string{"a", "b", "c"}, cli.Tags)
	assert.Equal(t, 4, cli.Verbosity)
	assert.Equal(t, []kong.Origin{commandLine("--tags at argument 1"), commandLine("-t at argument 3")},
		ctx.Origins(valueFor(t, k, &cli.Tags)))
	assert.Equal(t, []kong.Origin{commandLine("-l at argument 5"), commandLine("--labels at argument 8")},
		ctx.Origins(valueFor(t, k, &cli.Labels)))
	v2, v7 := commandLine("-v at argument 2"), commandLine("-v at argument 7")
	assert.Equal(t, []kong.Origin{v2, v2, v2, v7}, ctx.Origins(valueFor(t, k, &cli.Verbosity)))
	assert.Equal(t, v7, ctx.Origin(valueFor(t, k, &cli.Verbosity)))
}

func TestOriginLastWinsDropsLoserOccurrences(t *testing.T) {
	var cli struct {
		JSON bool `lastwins:"format"`
		Text bool `lastwins:"format"`
	}
	k := mustNew(t, &cli)
	ctx, err := k.Parse([]string{"--json", "--text"})
	assert.NoError(t, err)
	assert.Equal(t, kong.Origin{}, ctx.Origin(valueFor(t, k, &cli.JSON)))
	assert.Equal(t, commandLine("--text at argument 2"), ctx.Origin(valueFor(t, k, &cli.Text)))
}

func TestOriginIsParseLocal(t *testing.T) {
	var cli struct {
		Tags []string
		Port int `default:"80"`
	}
	k := mustNew(t, &cli)
	first, err := k.Parse([]string{"--tags=a", "--port=1"})
	assert.NoError(t, err)
	second, err := k.Parse([]string{"--tags=b", "--tags=c"})
	assert.NoError(t, err)
	tags, port := valueFor(t, k, &cli.Tags), valueFor(t, k, &cli.Port)
	assert.Equal(t, []kong.Origin{commandLine("--tags at argument 1")}, first.Origins(tags))
	assert.Equal(t, commandLine("--port at argument 2"), first.Origin(port))
	assert.Equal(t, []kong.Origin{commandLine("--tags at argument 1"), commandLine("--tags at argument 2")}, second.Origins(tags))
	assert.Equal(t, kong.Origin{Source: "default"}, second.Origin(port))
}

// portResolver is a resolver that does not report origins.
func portResolver(port int) kong.ResolverFunc {
	return func(_ *kong.Context, _ *kong.Path, flag *kong.Flag) (any, error) {
		if flag.Name == "port" {
			return port, nil
		}
		return nil, nil
	}
}

func TestOriginLegacyResolver(t *testing.T) {
	var cli struct {
		Port int
	}
	k := mustNew(t, &cli, kong.Resolvers(portResolver(5)))
	ctx, err := k.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, 5, cli.Port)
	origin := ctx.Origin(valueFor(t, k, &cli.Port))
	assert.Equal(t, kong.Origin{Source: "resolver"}, origin)
	assert.Equal(t, "resolver", origin.String())
}

// customOriginResolver reports its own source name and location format.
type customOriginResolver struct{ kong.ResolverFunc }

func (r customOriginResolver) ResolveOrigin(ctx *kong.Context, parent *kong.Path, flag *kong.Flag) (any, kong.Origin, error) {
	value, err := r.Resolve(ctx, parent, flag)
	return value, kong.Origin{Source: "vault", Location: "secret/app#" + flag.Name}, err
}

func TestOriginCustomResolverSource(t *testing.T) {
	var cli struct {
		Port int
	}
	k := mustNew(t, &cli, kong.Resolvers(customOriginResolver{portResolver(6)}))
	ctx, err := k.Parse(nil)
	assert.NoError(t, err)
	origin := ctx.Origin(valueFor(t, k, &cli.Port))
	assert.Equal(t, kong.Origin{Source: "vault", Location: "secret/app#port"}, origin)
	assert.Equal(t, "vault: secret/app#port", origin.String())
}

type legacyConfigResolver struct{ kong.ResolverFunc }

func TestOriginLegacyConfigLoader(t *testing.T) {
	var cli struct {
		Port int
	}
	path := writeConfig(t, `{}`)
	loader := func(io.Reader) (kong.Resolver, error) {
		return &legacyConfigResolver{portResolver(7)}, nil
	}
	k := mustNew(t, &cli, kong.Configuration(loader, path))
	ctx, err := k.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, kong.Origin{Source: "resolver"}, ctx.Origin(valueFor(t, k, &cli.Port)))
}

func TestJSONResolveReturnsRawValues(t *testing.T) {
	var cli struct {
		Port   int
		Server struct {
			Name string
		} `embed:"" prefix:"server."`
		Missing string
	}
	r, err := kong.JSON(strings.NewReader(`{"port": 8080, "server": {"name": "x"}}`))
	assert.NoError(t, err)
	k := mustNew(t, &cli)
	values := map[string]any{}
	for _, flag := range k.Model.Flags {
		value, err := r.Resolve(nil, nil, flag)
		assert.NoError(t, err)
		values[flag.Name] = value
	}
	assert.Equal(t, map[string]any{"help": nil, "port": float64(8080), "server.name": "x", "missing": nil}, values)
}

func TestOriginString(t *testing.T) {
	tests := []struct {
		origin kong.Origin
		want   string
	}{
		{kong.Origin{}, "unset"},
		{kong.Origin{Source: "default"}, "default"},
		{commandLine("-p at argument 3"), "command-line: -p at argument 3"},
		{kong.Origin{Source: "env", Location: "APP_PORT"}, "env: APP_PORT"},
	}
	for _, test := range tests {
		assert.Equal(t, test.want, test.origin.String())
	}
}

func TestJSONOriginsAroundArrays(t *testing.T) {
	var cli struct {
		Port   int
		Server struct {
			Host string
		} `embed:"" prefix:"server."`
	}
	r, err := kong.JSON(strings.NewReader(`{
  "port": 42,
  "items": [{"port": 1}, [{"server": {"host": "]"}}], null],
  "server": {"empty": [], "host": "example"}
}`))
	assert.NoError(t, err)
	k := mustNew(t, &cli, kong.Resolvers(r))
	ctx, err := k.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, 42, cli.Port)
	assert.Equal(t, "example", cli.Server.Host)
	assert.Equal(t, "2:3 at key port", ctx.Origin(valueFor(t, k, &cli.Port)).Location)
	assert.Equal(t, "4:27 at key server.host", ctx.Origin(valueFor(t, k, &cli.Server.Host)).Location)
}

func BenchmarkJSONResolverArray(b *testing.B) {
	const item = `{"name":"worker","ports":[8080,8081],"options":{"enabled":true}}`
	input := `{"workers":[` + strings.Repeat(item+",", 999) + item + `],"port":42}`
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := kong.JSON(strings.NewReader(input)); err != nil {
			b.Fatal(err)
		}
	}
}
