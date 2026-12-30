package kong_test

import (
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/alecthomas/kong"
)

// A literal that fits a float64 exactly can still lose its last digits when the
// resolver writes the shortest decimal for the float into a slice or a map
// (2^60 came out as 1152921504606847000, math.MinInt64 as -9223372036854776000).
func TestJSONIntegerPrecisionInCollectionsOfExactFloats(t *testing.T) {
	var cli struct {
		IDs    []int64 `name:"ids"`
		Sizes  map[string]int64
		Budget float64
	}
	r, err := kong.JSON(strings.NewReader(`{
		"ids":[1152921504606846976,-9223372036854775808],
		"sizes":{"large":1152921504606846976},
		"budget":1152921504606846976
	}`))
	assert.NoError(t, err)
	parser := kong.Must(&cli, kong.Resolvers(r))
	_, err = parser.Parse(nil)
	assert.NoError(t, err)
	assert.Equal(t, []int64{1152921504606846976, -9223372036854775808}, cli.IDs)
	assert.Equal(t, map[string]int64{"large": 1152921504606846976}, cli.Sizes)
	assert.Equal(t, float64(1152921504606846976), cli.Budget)
}
