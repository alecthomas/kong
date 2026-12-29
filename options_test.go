package kong

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestOptions(t *testing.T) {
	var cli struct{}
	p, err := New(&cli, Name("name"), Description("description"), Writers(nil, nil), Exit(nil))
	assert.NoError(t, err)
	assert.Equal(t, "name", p.Model.Name)
	assert.Equal(t, "description", p.Model.Help)
	assert.Zero(t, p.Stdout)
	assert.Zero(t, p.Stderr)
	assert.Zero(t, p.Exit)
}

type impl string

func (impl) Method() {}

func TestBindTo(t *testing.T) {
	type iface interface {
		Method()
	}

	saw := ""
	method := func(i iface) error {
		saw = string(i.(impl)) //nolint
		return nil
	}

	var cli struct{}

	p, err := New(&cli, BindTo(impl("foo"), (*iface)(nil)))
	assert.NoError(t, err)
	err = callFunction(reflect.ValueOf(method), p.bindings)
	assert.NoError(t, err)
	assert.Equal(t, "foo", saw)
}

func TestBindFor(t *testing.T) {
	type key struct{}
	var saw any
	method := func(ctx context.Context) error {
		saw = ctx.Value(key{})
		return nil
	}

	var cli struct{}

	p, err := New(&cli, BindFor(context.WithValue(context.Background(), key{}, "foo")))
	assert.NoError(t, err)
	err = callFunction(reflect.ValueOf(method), p.bindings)
	assert.NoError(t, err)
	assert.Equal(t, "foo", saw)
}

func TestInvalidCallback(t *testing.T) {
	type iface interface {
		Method()
	}

	saw := ""
	method := func(i iface) string {
		saw = string(i.(impl)) //nolint
		return saw
	}

	var cli struct{}

	p, err := New(&cli, BindTo(impl("foo"), (*iface)(nil)))
	assert.NoError(t, err)
	err = callFunction(reflect.ValueOf(method), p.bindings)
	assert.EqualError(t, err, `return value of func(kong.iface) string must implement "error"`)
}

type zrror struct{}

func (*zrror) Error() string {
	return "error"
}

func TestCallbackCustomError(t *testing.T) {
	type iface interface {
		Method()
	}

	saw := ""
	method := func(i iface) *zrror {
		saw = string(i.(impl)) //nolint
		return nil
	}

	var cli struct{}

	p, err := New(&cli, BindTo(impl("foo"), (*iface)(nil)))
	assert.NoError(t, err)
	err = callFunction(reflect.ValueOf(method), p.bindings)
	assert.NoError(t, err)
	assert.Equal(t, "foo", saw)
}

type bindToProviderCLI struct {
	Filled bool `default:"true"`
	Called bool
	Cmd    bindToProviderCmd `cmd:""`
}

type boundThing struct {
	Filled bool
}

type bindToProviderCmd struct{}

func (*bindToProviderCmd) Run(cli *bindToProviderCLI, b *boundThing) error {
	cli.Called = true
	return nil
}

func TestBindToProvider(t *testing.T) {
	var cli bindToProviderCLI
	app, err := New(&cli, BindToProvider(func(cli *bindToProviderCLI) (*boundThing, error) {
		assert.True(t, cli.Filled, "CLI struct should have already been populated by Kong")
		return &boundThing{Filled: cli.Filled}, nil
	}))
	assert.NoError(t, err)
	ctx, err := app.Parse([]string{"cmd"})
	assert.NoError(t, err)
	err = ctx.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Called)
}

func TestBindSingletonProvider(t *testing.T) {
	type (
		Connection struct{}
		ClientA    struct{ conn *Connection }
		ClientB    struct{ conn *Connection }
	)

	var numConnections int
	newConnection := func() *Connection {
		numConnections++
		return &Connection{}
	}

	var cli struct{}
	app, err := New(&cli,
		BindSingletonProvider(newConnection),
		BindToProvider(func(conn *Connection) *ClientA {
			return &ClientA{conn: conn}
		}),
		BindToProvider(func(conn *Connection) *ClientB {
			return &ClientB{conn: conn}
		}),
	)
	assert.NoError(t, err)

	ctx, err := app.Parse([]string{})
	assert.NoError(t, err)

	_, err = ctx.Call(func(a *ClientA, b *ClientB) {
		assert.NotZero(t, a.conn)
		assert.NotZero(t, b.conn)

		assert.Equal(t, 1, numConnections, "expected newConnection to be called only once")
	})
	assert.NoError(t, err)
}

func TestFlagNamer(t *testing.T) {
	var cli struct {
		SomeFlag string
	}
	app, err := New(&cli, FlagNamer(strings.ToUpper))
	assert.NoError(t, err)
	assert.Equal(t, "SOMEFLAG", app.Model.Flags[1].Name)
}

type npError string

func (e npError) Error() string {
	return "ERROR: " + string(e)
}

func TestCallbackNonPointerError(t *testing.T) {
	method := func() error {
		return npError("failed")
	}

	var cli struct{}

	p, err := New(&cli)
	assert.NoError(t, err)
	err = callFunction(reflect.ValueOf(method), p.bindings)
	assert.EqualError(t, err, "ERROR: failed")
}

type structError struct {
	msg string
}

func (e structError) Error() string {
	return "ERROR: " + e.msg
}

func TestBindSingletonProviderValueTypedError(t *testing.T) {
	var cli struct{}
	app, err := New(&cli, BindSingletonProvider(func() (string, error) {
		return "", structError{msg: "failed"}
	}))
	assert.NoError(t, err)

	ctx, err := app.Parse(nil)
	assert.NoError(t, err)
	_, err = ctx.Call(func(string) {})
	assert.EqualError(t, err, "ERROR: failed")
}

func TestRejectDuplicateFlags(t *testing.T) {
	type cli struct {
		Out     string            `short:"o"`
		Count   int               `type:"counter" short:"v"`
		Verbose bool              `negatable:""`
		Files   []string          `short:"f"`
		Labels  map[string]string `short:"l"`
		Cmd     struct {
			Dir string
		} `cmd:""`
	}

	t.Run("scalar flag provided twice", func(t *testing.T) {
		var c cli
		p, err := New(&c, RejectDuplicateFlags())
		assert.NoError(t, err)
		_, err = p.Parse([]string{"--out=a", "-o", "b"})
		assert.EqualError(t, err, "flag --out provided multiple times")
	})

	t.Run("scalar flag in subcommand provided twice", func(t *testing.T) {
		var c cli
		p, err := New(&c, RejectDuplicateFlags())
		assert.NoError(t, err)
		_, err = p.Parse([]string{"cmd", "--dir=a", "--dir=b"})
		assert.EqualError(t, err, "flag --dir provided multiple times")
	})

	t.Run("environment value does not count as an occurrence", func(t *testing.T) {
		t.Setenv("KONG_TEST_OUT", "from-env")
		var c struct {
			Out string `env:"KONG_TEST_OUT"`
		}
		p, err := New(&c, RejectDuplicateFlags())
		assert.NoError(t, err)
		_, err = p.Parse([]string{"--out=from-cli"})
		assert.NoError(t, err)
		assert.Equal(t, "from-cli", c.Out)
	})

	t.Run("repeatable flags may be provided multiple times", func(t *testing.T) {
		var c cli
		p, err := New(&c, RejectDuplicateFlags())
		assert.NoError(t, err)
		_, err = p.Parse([]string{"-vv", "--count", "-f", "a", "--files=b", "-l", "k=v", "--labels=x=y", "--verbose", "--no-verbose", "cmd"})
		assert.NoError(t, err)
		assert.Equal(t, 3, c.Count)
		assert.Equal(t, []string{"a", "b"}, c.Files)
		assert.Equal(t, map[string]string{"k": "v", "x": "y"}, c.Labels)
		assert.Equal(t, false, c.Verbose)
	})

	t.Run("last wins peer overrides earlier occurrence", func(t *testing.T) {
		var c struct {
			JSON bool   `lastwins:"format"`
			YAML bool   `lastwins:"format"`
			Out  string `lastwins:"dest"`
			Dir  string `lastwins:"dest"`
		}
		p, err := New(&c, RejectDuplicateFlags())
		assert.NoError(t, err)
		_, err = p.Parse([]string{"--out=a", "--dir=b", "--out=c"})
		assert.NoError(t, err)
		assert.Equal(t, "c", c.Out)
	})

	t.Run("without the option the last value wins", func(t *testing.T) {
		var c cli
		p, err := New(&c)
		assert.NoError(t, err)
		_, err = p.Parse([]string{"--out=a", "--out=b", "cmd"})
		assert.NoError(t, err)
		assert.Equal(t, "b", c.Out)
	})
}
