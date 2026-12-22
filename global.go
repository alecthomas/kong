package kong

import (
	"os"
	"path/filepath"
)

// Parse constructs a new parser and parses the default command-line.
func Parse(cli any, options ...Option) *Context {
	parser, err := New(cli, options...)
	if err != nil {
		panic(err)
	}
	args := os.Args[1:]
	if parser.argv0AsFirstCommand {
		name := filepath.Base(os.Args[0])
		if matchesRootCommand(parser.Model, name) {
			args = append([]string{name}, args...)
		}
	}
	ctx, err := parser.Parse(args)
	parser.FatalIfErrorf(err)
	return ctx
}

func matchesRootCommand(app *Application, name string) bool {
	for _, command := range app.Children {
		if command.Type != CommandNode {
			continue
		}
		if name == command.Name {
			return true
		}
		for _, alias := range command.Aliases {
			if name == alias {
				return true
			}
		}
	}
	return false
}
