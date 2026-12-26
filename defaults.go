package kong

// ApplyDefaults if they are not already set.
func ApplyDefaults(target any, options ...Option) error {
	app, err := New(target, options...)
	if err != nil {
		return err
	}
	ctx, err := Trace(app, nil)
	if err != nil {
		return err
	}
	// Existing field values take precedence over values supplied by resolvers.
	var positionals []*Path
	if err := ctx.visitResolvableValues(func(path *Path, value *Value) error {
		if reflectValueIsZero(value.Target) {
			return nil
		}
		ctx.values[value] = value.Target
		if value.Flag == nil {
			positionals = append(positionals, &Path{Parent: path.Node(), Positional: value, Resolved: true})
		}
		return nil
	}); err != nil {
		return err
	}
	ctx.Path = append(ctx.Path, positionals...)
	if err := ctx.Resolve(); err != nil {
		return err
	}
	if err = ctx.ApplyDefaults(); err != nil {
		return err
	}
	return ctx.validate(true)
}
