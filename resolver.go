package kong

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// A Resolver resolves a Flag value from an external source.
//
// A Resolver may also implement OriginResolver to report where its values came from.
type Resolver interface {
	// Validate configuration against Application.
	//
	// This can be used to validate that all provided configuration is valid within  this application.
	Validate(app *Application) error

	// Resolve the value for a Flag. Return nil when no value is available.
	Resolve(context *Context, parent *Path, flag *Flag) (any, error)
}

// EarlyResolver can supply initial values before BeforeResolve hooks run.
// Registration order still determines final precedence.
type EarlyResolver interface {
	Resolver

	// ResolveDuringReset reports whether Kong can call this resolver during
	// Context.Reset, without state established by BeforeResolve hooks.
	// Its result must remain stable for the duration of a parse.
	ResolveDuringReset() bool
}

// PositionalResolver optionally resolves positional arguments as well as flags.
//
// Returning nil leaves the positional unset; the last non-nil result wins. The
// Origin reports where the value came from. If it has no Source, "resolver" is
// used.
type PositionalResolver interface {
	Resolver
	ResolvePositional(context *Context, parent *Path, positional *Positional) (any, Origin, error)
}

// ResolverFunc is a convenience type for non-validating Resolvers.
type ResolverFunc func(context *Context, parent *Path, flag *Flag) (any, error)

var _ Resolver = ResolverFunc(nil)

func (r ResolverFunc) Resolve(context *Context, parent *Path, flag *Flag) (any, error) { //nolint: revive
	return r(context, parent, flag)
}
func (r ResolverFunc) Validate(app *Application) error { return nil } //nolint: revive

// JSON returns a Resolver that retrieves flag and positional values from a JSON source.
//
// Value names are used as JSON keys indirectly, by trying snake_case and camelCase variants.
//
// The Resolver implements OriginResolver and PositionalResolver, reporting the
// source "json" and the matched key with its line and column. The location
// includes the file name if r has a Name method, as *os.File does.
func JSON(r io.Reader) (Resolver, error) {
	values := map[string]any{}
	// Capture only the bytes the decoder reads, so reading r is unchanged.
	var input bytes.Buffer
	decoder := json.NewDecoder(io.TeeReader(r, &input))
	decoder.UseNumber()
	if err := decoder.Decode(&values); err != nil {
		return nil, err
	}
	if _, err := preserveJSONIntegers(values); err != nil {
		return nil, err
	}
	resolver := newJSONResolver(values, input.Bytes())
	if named, ok := r.(interface{ Name() string }); ok {
		resolver.file = named.Name()
	}
	return resolver, nil
}

// Keep the resolver's float64 values except when that would change an integer
// literal. json.Number also preserves the literal when transcoding maps and slices.
func preserveJSONIntegers(value any) (any, error) {
	switch v := value.(type) {
	case json.Number:
		n, err := v.Float64()
		if err != nil {
			return nil, err
		}
		if (n >= 1<<53 || n <= -(1<<53)) && !strings.ContainsAny(v.String(), ".eE") &&
			(strconv.FormatFloat(n, 'f', 0, 64) != v.String() || strconv.FormatFloat(n, 'f', -1, 64) != v.String()) {
			return v, nil
		}
		return n, nil
	case map[string]any:
		for key, child := range v {
			normalized, err := preserveJSONIntegers(child)
			if err != nil {
				return nil, err
			}
			v[key] = normalized
		}
	case []any:
		for i, child := range v {
			normalized, err := preserveJSONIntegers(child)
			if err != nil {
				return nil, err
			}
			v[i] = normalized
		}
	}
	return value, nil
}

type jsonResolver struct {
	values map[string]any
	file   string
	// keys maps a key path, joined by jsonKeySep, to the byte offset of the
	// key's last occurrence, which is the one decoding keeps.
	keys map[string]int
	// lines holds the byte offset of the start of each line.
	lines []int
}

var (
	_ OriginResolver     = (*jsonResolver)(nil)
	_ PositionalResolver = (*jsonResolver)(nil)
)

// jsonKeySep joins key paths. It can't be confused with "." in a key.
const jsonKeySep = "\x00"

func newJSONResolver(values map[string]any, data []byte) *jsonResolver {
	r := &jsonResolver{values: values, keys: map[string]int{}, lines: []int{0}}
	for i, b := range data {
		if b == '\n' {
			r.lines = append(r.lines, i+1)
		}
	}
	// The data has already decoded successfully, so a failure here can only
	// leave positions unknown.
	_ = indexJSONKeys(json.NewDecoder(bytes.NewReader(data)), data, []string{}, r.keys)
	return r
}

// indexJSONKeys records the offset of every object key reachable through
// objects alone. A nil path marks a value inside an array, whose keys are not
// recorded because resolution never descends into arrays.
func indexJSONKeys(dec *json.Decoder, data []byte, path []string, keys map[string]int) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	switch token {
	case json.Delim('{'):
		for dec.More() {
			start := jsonKeyStart(data, int(dec.InputOffset()))
			token, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ := token.(string)
			var child []string
			if path != nil {
				child = make([]string, 0, len(path)+1)
				child = append(append(child, path...), key)
				keys[strings.Join(child, jsonKeySep)] = start
			}
			if err := indexJSONKeys(dec, data, child, keys); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	case json.Delim('['):
		for dec.More() {
			if err := indexJSONKeys(dec, data, nil, keys); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	}
	return nil
}

// jsonKeyStart returns the offset of the key that follows offset, skipping
// the whitespace and comma that the decoder does not return as tokens.
func jsonKeyStart(data []byte, offset int) int {
	for offset < len(data) && strings.IndexByte(" \t\r\n,", data[offset]) >= 0 {
		offset++
	}
	return offset
}

func (r *jsonResolver) Validate(*Application) error { return nil }

func (r *jsonResolver) Resolve(_ *Context, _ *Path, flag *Flag) (any, error) {
	value, _ := r.lookup(flag.Name)
	return value, nil
}

func (r *jsonResolver) ResolveOrigin(_ *Context, _ *Path, flag *Flag) (any, Origin, error) {
	value, origin := r.resolve(flag.Name)
	return value, origin, nil
}

func (r *jsonResolver) ResolvePositional(_ *Context, _ *Path, positional *Positional) (any, Origin, error) {
	value, origin := r.resolve(positional.Name)
	return value, origin, nil
}

// resolve returns the value for name and the origin of the key that matched it.
func (r *jsonResolver) resolve(name string) (any, Origin) {
	value, path := r.lookup(name)
	if path == nil {
		return nil, Origin{}
	}
	// The location reads "[<file>:]<line>:<column> at key <key>", with the
	// position omitted if unknown. Columns count bytes.
	positions := []string{}
	if r.file != "" {
		positions = append(positions, r.file)
	}
	if offset, ok := r.keys[strings.Join(path, jsonKeySep)]; ok {
		line := sort.Search(len(r.lines), func(i int) bool { return r.lines[i] > offset })
		column := offset - r.lines[line-1] + 1
		positions = append(positions, strconv.Itoa(line), strconv.Itoa(column))
	}
	location := "key " + strings.Join(path, ".")
	if len(positions) > 0 {
		location = strings.Join(positions, ":") + " at " + location
	}
	return value, Origin{Source: "json", Location: location}
}

// lookup returns the value for name and the key path that matched it, or a
// nil path if no key matched.
func (r *jsonResolver) lookup(name string) (any, []string) {
	key := strings.ReplaceAll(name, "-", "_")
	snakeCaseName := snakeCase(name)
	if raw, ok := r.values[key]; ok {
		return raw, []string{key}
	} else if raw, ok = r.values[snakeCaseName]; ok {
		return raw, []string{snakeCaseName}
	}
	var raw any = r.values
	parts := strings.Split(key, ".")
	for _, part := range parts {
		values, ok := raw.(map[string]any)
		if !ok {
			return nil, nil
		}
		raw, ok = values[part]
		if !ok {
			return nil, nil
		}
	}
	return raw, parts
}

func snakeCase(name string) string {
	name = strings.Join(strings.Split(strings.Title(name), "-"), "") //nolint:staticcheck // Unicode punctuation not an issue
	return strings.ToLower(name[:1]) + name[1:]
}

type envarResolver struct{}

var (
	_ EarlyResolver      = envarResolver{}
	_ OriginResolver     = envarResolver{}
	_ PositionalResolver = envarResolver{}
)

// EnvResolver resolves values from the first set environment variable in each
// env tag, reporting the source "env" and the variable name.
func EnvResolver() Resolver { return envarResolver{} }

func (envarResolver) ResolveDuringReset() bool { return true }

func (envarResolver) Validate(*Application) error { return nil }

func (envarResolver) Resolve(_ *Context, _ *Path, flag *Flag) (any, error) {
	value, _ := resolveEnvar(flag.Value)
	return value, nil
}

func (envarResolver) ResolveOrigin(_ *Context, _ *Path, flag *Flag) (any, Origin, error) {
	value, origin := resolveEnvar(flag.Value)
	return value, origin, nil
}

func (envarResolver) ResolvePositional(_ *Context, _ *Path, positional *Positional) (any, Origin, error) {
	value, origin := resolveEnvar(positional)
	return value, origin, nil
}

// resolveEnvar returns the first set variable, even if it is empty.
func resolveEnvar(value *Value) (any, Origin) {
	for _, name := range value.Tag.Envs {
		if env, ok := os.LookupEnv(name); ok {
			return env, Origin{Source: "env", Location: name}
		}
	}
	return nil, Origin{}
}
