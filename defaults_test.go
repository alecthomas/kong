package kong

import (
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
)

func TestApplyDefaults(t *testing.T) {
	type CLI struct {
		Str      string        `default:"str"`
		Duration time.Duration `default:"30s"`
	}
	tests := []struct {
		name     string
		target   CLI
		expected CLI
	}{
		{name: "DefaultsWhenNotSet",
			expected: CLI{Str: "str", Duration: time.Second * 30}},
		{name: "PartiallySetDefaults",
			target:   CLI{Duration: time.Second},
			expected: CLI{Str: "str", Duration: time.Second}},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			err := ApplyDefaults(&tt.target)
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, tt.target)
		})
	}
}

func TestApplyDefaultsWithEnvars(t *testing.T) {
	type CLI struct {
		Flag string `env:"KONG_DEFAULT_FLAG" default:"fallback"`
		Arg  string `arg:"" optional:"" env:"KONG_DEFAULT_ARG"`
	}
	t.Setenv("KONG_DEFAULT_FLAG", "from-env")
	t.Setenv("KONG_DEFAULT_ARG", "from-arg-env")

	var empty CLI
	assert.NoError(t, ApplyDefaults(&empty))
	assert.Equal(t, CLI{Flag: "from-env", Arg: "from-arg-env"}, empty)

	prefilled := CLI{Flag: "explicit", Arg: "explicit-arg"}
	assert.NoError(t, ApplyDefaults(&prefilled))
	assert.Equal(t, CLI{Flag: "explicit", Arg: "explicit-arg"}, prefilled)
}

func TestApplyDefaultsPreservesRequiredArguments(t *testing.T) {
	type CLI struct {
		Source string `arg:""`
		Target string `arg:""`
		Color  string `default:"red"`
	}

	prefilled := CLI{Source: "input", Target: "output"}
	assert.NoError(t, ApplyDefaults(&prefilled))
	assert.Equal(t, CLI{Source: "input", Target: "output", Color: "red"}, prefilled)

	missingFirst := CLI{Target: "output"}
	err := ApplyDefaults(&missingFirst)
	assert.Error(t, err)
	assert.Equal(t, `expected "<source>"`, err.Error())
}

func TestApplyDefaultsIgnoresResolverForPrefilledFlag(t *testing.T) {
	type CLI struct {
		Count int    `env:"KONG_TEST_PREFILLED_COUNT" default:"10"`
		Name  string `default:"example"`
	}

	t.Setenv("KONG_TEST_PREFILLED_COUNT", "invalid")
	prefilled := CLI{Count: 2}
	assert.NoError(t, ApplyDefaults(&prefilled))
	assert.Equal(t, CLI{Count: 2, Name: "example"}, prefilled)

	var unset CLI
	assert.Error(t, ApplyDefaults(&unset))
}
