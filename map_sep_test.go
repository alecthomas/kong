package kong

import (
	"bytes"
	"reflect"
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

// A stand-in for a mapper registered by the user; it ignores the sep tag.
var mapSepCustomMapper = MapperFunc(func(*DecodeContext, reflect.Value) error { return nil })

// Map-shaped field types whose decoders do not use the sep tag: a MapperValue, a
// TextUnmarshaler, and a MapperValue that is also a PlaceHolderProvider.
type mapSepMapperValue map[string]string

func (mapSepMapperValue) Decode(*DecodeContext) error { return nil }

type mapSepTextValue map[string]string

func (mapSepTextValue) UnmarshalText([]byte) error { return nil }

type mapSepSelfValue map[string]string

func (*mapSepSelfValue) Decode(*DecodeContext) error { return nil }
func (*mapSepSelfValue) PlaceHolder(*Flag) string    { return "SELF-PLACEHOLDER" }

// A map type without methods, so a registered mapper decides how it is decoded.
type mapSepPlainValue map[string]string

func TestMapAssignmentSeparatorPlaceholder(t *testing.T) {
	var cli struct {
		Colon        map[string]string  `name:"colon" sep:":"`
		ColonSingle  map[string]string  `name:"colon-single" sep:":" mapsep:"none"`
		Default      map[string]string  `name:"default"`
		Equals       map[string]string  `name:"equals" sep:"="`
		SepNone      map[string]string  `name:"sep-none" sep:"none"`
		Placeholder  map[string]string  `name:"placeholder" sep:":" placeholder:"PH"`
		HasDefault   map[string]string  `name:"has-default" sep:":" default:"a:1"`
		Ptr          *map[string]string `name:"ptr" sep:":"`
		SliceValued  map[string][]int   `name:"slice-valued" sep:":"`
		IntValued    map[string]int     `name:"int-valued" sep:":"`
		CustomMapper mapSepMapperValue  `name:"custom-mapper" sep:":"`
		CustomText   mapSepTextValue    `name:"custom-text" sep:":"`
		CustomSelf   mapSepSelfValue    `name:"custom-self" sep:":"`
	}
	tests := map[string]string{
		"colon":         "KEY:VALUE;...",
		"colon-single":  "KEY:VALUE",
		"default":       "KEY=VALUE;...",
		"equals":        "KEY=VALUE;...",
		"sep-none":      "KEY=VALUE;...",
		"placeholder":   "PH",
		"has-default":   "a:1",
		"ptr":           "PTR",
		"slice-valued":  "KEY:VALUE;...",
		"int-valued":    "KEY:VALUE;...",
		"custom-mapper": "KEY=VALUE;...",
		"custom-text":   "KEY=VALUE;...",
		"custom-self":   "KEY=VALUE;...",
	}

	p, err := New(&cli)
	assert.NoError(t, err)
	for _, flag := range p.Model.Flags {
		if flag.Name == "help" {
			continue
		}
		want, ok := tests[flag.Name]
		assert.True(t, ok, "unknown flag name: %s", flag.Name)
		assert.Equal(t, want, flag.FormatPlaceHolder())
	}
}

func TestMapAssignmentSeparatorWithRegisteredMappers(t *testing.T) {
	var cli struct {
		ByName  map[string]string `name:"by-name" type:"custom" sep:":"`
		ByValue map[string]string `name:"by-value" sep:":"`
		Typed   mapSepPlainValue  `name:"typed" sep:":"`
	}
	p, err := New(&cli,
		NamedMapper("custom", mapSepCustomMapper),
		ValueMapper(&cli.ByValue, mapSepCustomMapper),
		TypeMapper(reflect.TypeOf(mapSepPlainValue{}), mapSepCustomMapper))
	assert.NoError(t, err)
	assert.Equal(t, "KEY=VALUE", flagPlaceholder(t, p, "by-name"))
	assert.Equal(t, "KEY=VALUE;...", flagPlaceholder(t, p, "by-value"))
	assert.Equal(t, "KEY=VALUE;...", flagPlaceholder(t, p, "typed"))
}

func TestMapAssignmentSeparatorWithReplacedKindMapper(t *testing.T) {
	var cli struct {
		M map[string]string `name:"kind" sep:":"`
	}
	p, err := New(&cli, KindMapper(reflect.Map, mapSepCustomMapper))
	assert.NoError(t, err)
	assert.Equal(t, "KEY=VALUE;...", flagPlaceholder(t, p, "kind"))
}

func TestMapAssignmentSeparatorWithoutMapper(t *testing.T) {
	flag := &Flag{Value: &Value{
		Name:   "set",
		Target: reflect.ValueOf(map[string]string(nil)),
		Tag:    &Tag{Sep: ':', MapSep: -1},
	}}
	assert.Equal(t, "KEY=VALUE", flag.FormatPlaceHolder())
}

func TestMapAssignmentSeparatorHelp(t *testing.T) {
	var cli struct {
		Set       map[string]string `name:"set" sep:":"`
		SetSingle map[string]string `name:"set-single" sep:":" mapsep:"none"`
		Default   map[string]string `name:"default"`
	}
	w := &bytes.Buffer{}
	k, err := New(&cli,
		Name("test"),
		Writers(w, w),
		Exit(func(int) {}))
	assert.NoError(t, err)
	_, _ = k.Parse([]string{"--help"})
	assert.Contains(t, w.String(), "--set=KEY:VALUE;...")
	assert.Contains(t, w.String(), "--set-single=KEY:VALUE")
	assert.Contains(t, w.String(), "--default=KEY=VALUE;...")
}

func flagPlaceholder(t *testing.T, k *Kong, name string) string {
	t.Helper()
	for _, flag := range k.Model.Flags {
		if flag.Name == name {
			return flag.FormatPlaceHolder()
		}
	}
	t.Fatalf("no flag named %q", name)
	return ""
}

func parseMap(t *testing.T, cli any, args ...string) {
	t.Helper()
	p, err := New(cli)
	assert.NoError(t, err)
	_, err = p.Parse(args)
	assert.NoError(t, err)
}
