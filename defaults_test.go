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
