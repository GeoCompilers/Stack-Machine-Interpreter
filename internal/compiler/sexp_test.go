package compiler_test

import (
	"bytes"
	"strings"
	"testing"

	"stack-machine-interpreter/internal/compiler"
	"stack-machine-interpreter/internal/interpreter"
)

func TestInvalidSExpressionAST(t *testing.T) {
	for _, expression := range []string{
		`{"sexp":"Pair"}`, `{"sexp":null,"args":[]}`, `{"sexp":1,"args":[]}`,
		`{"sexp":"","args":[]}`, `{"sexp":"Pair","args":null}`,
		`{"sexp":"Pair","args":{}}`, `{"sexp":"Pair","args":[null]}`,
		`{"sexp":"Pair","args":[{"const":1},{}]}`,
		`{"sexp":"Pair","args":[],"extra":1}`, `{"args":[]}`,
	} {
		t.Run(expression, func(t *testing.T) {
			ast := []byte(`{"write":` + expression + `}`)
			code, err := compiler.Compile(ast)
			if err == nil || code != nil {
				t.Fatalf("compiler accepted invalid AST: %s", ast)
			}
			var out bytes.Buffer
			if err := interpreter.Run(ast, strings.NewReader(""), &out); err == nil || out.Len() != 0 {
				t.Fatalf("interpreter accepted invalid AST: %s", ast)
			}
		})
	}
}
