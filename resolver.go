package kong

import (
	"bytes"
	"encoding/json"
	"io"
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

	// Resolve the value for a Flag.
	Resolve(context *Context, parent *Path, flag *Flag) (any, error)
}

// ResolverFunc is a convenience type for non-validating Resolvers.
type ResolverFunc func(context *Context, parent *Path, flag *Flag) (any, error)

var _ Resolver = ResolverFunc(nil)

func (r ResolverFunc) Resolve(context *Context, parent *Path, flag *Flag) (any, error) { //nolint: revive
	return r(context, parent, flag)
}
func (r ResolverFunc) Validate(app *Application) error { return nil } //nolint: revive

// JSON returns a Resolver that retrieves values from a JSON source.
//
// Flag names are used as JSON keys indirectly, by trying snake_case and camelCase variants.
//
// The Resolver implements OriginResolver, reporting the source "json" and the
// matched key with its line and column. The location includes the file name if
// r has a Name method, as *os.File does.
func JSON(r io.Reader) (Resolver, error) {
	values := map[string]any{}
	// Capture only the bytes the decoder reads, so reading r is unchanged.
	var input bytes.Buffer
	err := json.NewDecoder(io.TeeReader(r, &input)).Decode(&values)
	if err != nil {
		return nil, err
	}
	resolver := newJSONResolver(values, input.Bytes())
	if named, ok := r.(interface{ Name() string }); ok {
		resolver.file = named.Name()
	}
	return resolver, nil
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

var _ OriginResolver = (*jsonResolver)(nil)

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
	value, _ := r.lookup(flag)
	return value, nil
}

func (r *jsonResolver) ResolveOrigin(_ *Context, _ *Path, flag *Flag) (any, Origin, error) {
	value, path := r.lookup(flag)
	if path == nil {
		return nil, Origin{}, nil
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
	return value, Origin{Source: "json", Location: location}, nil
}

// lookup returns the value for flag and the key path that matched it, or a
// nil path if no key matched.
func (r *jsonResolver) lookup(flag *Flag) (any, []string) {
	name := strings.ReplaceAll(flag.Name, "-", "_")
	snakeCaseName := snakeCase(flag.Name)
	if raw, ok := r.values[name]; ok {
		return raw, []string{name}
	} else if raw, ok = r.values[snakeCaseName]; ok {
		return raw, []string{snakeCaseName}
	}
	var raw any = r.values
	parts := strings.Split(name, ".")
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
