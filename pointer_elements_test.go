package kong_test

import (
	"math/big"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/alecthomas/kong"
)

type pointerMapperValue struct{ value string }

func (p *pointerMapperValue) Decode(ctx *kong.DecodeContext) error {
	return ctx.Scan.PopValueInto("value", &p.value)
}

func TestPointerElementUnmarshalers(t *testing.T) {
	t.Run("TextSlice", func(t *testing.T) {
		var cli struct{ N []*big.Int }
		p := mustNew(t, &cli)
		assert.NotPanics(t, func() {
			_, err := p.Parse([]string{"--n=1,2"})
			assert.NoError(t, err)
		})
		assert.Equal(t, 2, len(cli.N))
		assert.Equal(t, "1", cli.N[0].String())
		assert.Equal(t, "2", cli.N[1].String())
	})
	t.Run("TextMap", func(t *testing.T) {
		var cli struct{ N map[string]*big.Int }
		p := mustNew(t, &cli)
		assert.NotPanics(t, func() {
			_, err := p.Parse([]string{"--n=a=1"})
			assert.NoError(t, err)
		})
		assert.Equal(t, "1", cli.N["a"].String())
	})
	t.Run("MapperValuePositional", func(t *testing.T) {
		var cli struct {
			N []*pointerMapperValue `arg:""`
		}
		p := mustNew(t, &cli)
		assert.NotPanics(t, func() {
			_, err := p.Parse([]string{"a", "b"})
			assert.NoError(t, err)
		})
		assert.Equal(t, []*pointerMapperValue{{"a"}, {"b"}}, cli.N)
	})
}
