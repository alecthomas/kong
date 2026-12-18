package kong

import (
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestMapAssignmentSeparator(t *testing.T) {
	t.Run("positional map uses sep as assignment separator", func(t *testing.T) {
		var cli struct {
			Pairs map[string]string `arg:"" sep:":"`
		}
		parseMap(t, &cli, "a:1", "b:2")
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Pairs)
	})

	t.Run("flag map uses sep as assignment separator", func(t *testing.T) {
		var cli struct {
			Pairs map[string]string `name:"set" sep:":"`
		}
		parseMap(t, &cli, "--set=a:1;b:2")
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Pairs)
	})

	t.Run("flag map with slice values keeps comma as element separator", func(t *testing.T) {
		var cli struct {
			Pairs map[string][]int `name:"nums" sep:":" mapsep:";"`
		}
		parseMap(t, &cli, "--nums=a:1,2;b:3")
		assert.Equal(t, map[string][]int{"a": {1, 2}, "b": {3}}, cli.Pairs)
	})

	t.Run("default assignment separator is equals", func(t *testing.T) {
		var cli struct {
			Pairs map[string]string `name:"set"`
		}
		parseMap(t, &cli, "--set", "a=1;b=2")
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Pairs)
	})

	t.Run("sep none is still equals", func(t *testing.T) {
		var cli struct {
			Pairs map[string]string `name:"set" sep:"none"`
		}
		parseMap(t, &cli, "--set", "a=1;b=2")
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Pairs)
	})

	t.Run("malformed pair error uses the configured separator", func(t *testing.T) {
		var cli struct {
			Pairs map[string]string `name:"set" sep:":"`
		}
		p, err := New(&cli)
		assert.NoError(t, err)
		_, err = p.Parse([]string{"--set=a"})
		assert.Equal(t, `--set: expected "<key>:<value>" but got "a"`, err.Error())
	})
}

func parseMap(t *testing.T, cli any, args ...string) {
	t.Helper()
	p, err := New(cli)
	assert.NoError(t, err)
	_, err = p.Parse(args)
	assert.NoError(t, err)
}
