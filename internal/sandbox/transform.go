package sandbox

import (
	"github.com/evanw/esbuild/pkg/api"
)

const (
	// sourceName is the user's code's file name in stacks and errors.
	sourceName = "script.ts"
	// wrapHead and wrapTail make the code the body of an async function
	// expression, so top-level await and return work and the script's
	// completion value is the function, which defines no global. wrapHead
	// adds wrapperRows lines before the code.
	wrapHead    = "(async function __main() {\n"
	wrapTail    = "\n})"
	wrapperRows = 1
)

// transform strips TypeScript from code, wrapped as the body of __main. It
// returns the JavaScript and its source map, which maps back to the wrapped
// source. Async generators are compiled down, since goja lacks them.
func transform(code string) (js string, sourceMap []byte, err error) {
	res := api.Transform(wrapHead+code+wrapTail, api.TransformOptions{
		Loader:     api.LoaderTS,
		Target:     api.ES2022,
		Supported:  map[string]bool{"async-generator": false},
		Sourcefile: sourceName,
		Sourcemap:  api.SourceMapExternal,
		LogLevel:   api.LogLevelSilent,
	})
	if len(res.Errors) > 0 {
		m := res.Errors[0]
		se := &ScriptError{Name: "SyntaxError", Message: m.Text}
		if l := m.Location; l != nil {
			se.Frames = []Frame{{Line: l.Line - wrapperRows, Col: l.Column + 1}}
			se.LineText = l.LineText
		}
		return "", nil, se
	}
	return string(res.Code), res.Map, nil
}
