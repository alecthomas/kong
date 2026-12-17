package kong

import (
	"fmt"
)

// Origin describes where a value came from.
//
// Kong reports the sources "command-line", "env", "default" and "existing"
// (a value preserved by ApplyDefaults), and "resolver" for resolvers that do
// not implement OriginResolver. Other sources are named by their resolver.
// The zero Origin means no source supplied the value. Origin never contains
// the value itself.
type Origin struct {
	// Source names what supplied the value, eg. "command-line" or "json".
	Source string
	// Location is a free-form, human-readable position within the source, eg.
	// "-p at argument 2" or "app.json:18:5 at key server.port". It may be empty.
	Location string
}

// String returns a human-readable description of the origin.
func (o Origin) String() string {
	switch {
	case o.Source == "":
		return "unset"
	case o.Location == "":
		return o.Source
	}
	return o.Source + ": " + o.Location
}

// existingSource is the Source of a value that ApplyDefaults preserved.
const existingSource = "existing"

// OriginResolver may be implemented by a Resolver to report where its values
// came from.
//
// When a Resolver implements OriginResolver, Kong calls ResolveOrigin instead
// of Resolve. ResolveOrigin must return the same value as Resolve. If the
// returned Origin has no Source, "resolver" is used.
type OriginResolver interface {
	Resolver
	ResolveOrigin(context *Context, parent *Path, flag *Flag) (any, Origin, error)
}

func resolveWithOrigin(resolver Resolver, context *Context, parent *Path, flag *Flag) (value any, origin Origin, detailed bool, err error) {
	detailedResolver, ok := resolver.(OriginResolver)
	if !ok {
		value, err = resolver.Resolve(context, parent, flag)
		return value, Origin{Source: "resolver"}, false, err
	}
	value, origin, err = detailedResolver.ResolveOrigin(context, parent, flag)
	if origin.Source == "" {
		origin.Source = "resolver"
	}
	return value, origin, true, err
}

// resolvePositionalWithOrigin resolves positional through resolver if it is a
// PositionalResolver, and otherwise returns nil.
func resolvePositionalWithOrigin(resolver Resolver, context *Context, parent *Path, positional *Positional) (value any, origin Origin, detailed bool, err error) {
	positionalResolver, ok := resolver.(PositionalResolver)
	if !ok {
		return nil, Origin{}, false, nil
	}
	value, origin, err = positionalResolver.ResolvePositional(context, parent, positional)
	if origin.Source == "" {
		origin.Source = "resolver"
	}
	return value, origin, true, err
}

// Origin returns where the effective value of value came from in this parse,
// or the zero Origin if no source supplied it.
//
// For cumulative values, such as slices, maps and counters, it returns the
// last contributing occurrence; use Origins for all of them.
func (c *Context) Origin(value *Value) Origin {
	origins := c.origins[value]
	if len(origins) == 0 {
		return Origin{}
	}
	return origins[len(origins)-1]
}

// Origins returns every source that contributed to the effective value of
// value in this parse, in the order they were applied, or nil if no source
// supplied it.
//
// A scalar value has a single origin: the source that won precedence.
// Cumulative values have one origin per contributing occurrence, but entries
// merged into a map are not attributed individually. Values written directly
// by hooks or other user code are not detected.
func (c *Context) Origins(value *Value) []Origin {
	origins := c.origins[value]
	if len(origins) == 0 {
		return nil
	}
	return append([]Origin(nil), origins...)
}

// commandLineOrigin describes a flag or positional argument at argument index
// arg of Context.Args, or at an unknown index if arg is negative. Arguments
// are numbered from 1 in the description, like shell positional parameters.
func commandLineOrigin(arg int, flag string) Origin {
	location := flag
	if arg >= 0 {
		location = fmt.Sprintf("argument %d", arg+1)
		if flag != "" {
			location = flag + " at " + location
		}
	}
	return Origin{Source: "command-line", Location: location}
}

// accumulates reports whether repeated occurrences of value add to it rather
// than replacing it.
func accumulates(value *Value) bool {
	return value.IsCumulative() || value.IsCounter()
}

// addPending records the origin of an occurrence parsed into c.values.
func (c *Context) addPending(value *Value, origins ...Origin) {
	if c.pending == nil {
		c.pending = map[*Value][]Origin{}
	}
	if accumulates(value) {
		c.pending[value] = append(c.pending[value], origins...)
		return
	}
	c.pending[value] = origins[len(origins)-1:]
}

// addArgOrigins records the arguments a Mapper consumed from the command
// line since mark as the origins of value.
func (c *Context) addArgOrigins(value *Value, mark int) {
	consumed := c.scan.consumed[mark:]
	if len(consumed) == 0 {
		c.addPending(value, commandLineOrigin(-1, ""))
		return
	}
	origins := make([]Origin, 0, len(consumed))
	for _, arg := range consumed {
		origins = append(origins, commandLineOrigin(arg, ""))
	}
	c.addPending(value, origins...)
}

// setOrigin records the origin of the value written to value's target. The
// zero Origin records that no source supplied it.
func (c *Context) setOrigin(value *Value, origins ...Origin) {
	if c.origins == nil {
		c.origins = map[*Value][]Origin{}
	}
	if len(origins) == 1 && origins[0] == (Origin{}) {
		origins = nil
	}
	c.origins[value] = origins
}
