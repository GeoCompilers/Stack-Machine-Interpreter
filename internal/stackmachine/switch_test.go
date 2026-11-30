package stackmachine

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestPatternInstructions(t *testing.T) {
	for _, tc := range []struct{ name, code, output, message string }{
		{"duplicate_alias", `[{"BEGIN":[0,0]},{"STRING":"a"},"DUP",{"CONST":0},{"CONST":90},"SET","WRITE","END"]`, `"Z"`, ""},
		{"drop", `[{"BEGIN":[0,0]},{"CONST":1},{"CONST":2},"DROP","WRITE","END"]`, "1", ""},
		{"int", `[{"BEGIN":[0,0]},{"CONST":7},{"PATT":"int"},"WRITE","END"]`, "1", ""},
		{"string", `[{"BEGIN":[0,0]},{"STRING":""},{"PATT":"string"},"WRITE","END"]`, "1", ""},
		{"array", `[{"BEGIN":[0,0]},{"ARRAY":0},{"PATT":"array"},"WRITE","END"]`, "1", ""},
		{"sexp", `[{"BEGIN":[0,0]},{"SEXP":["Leaf",0]},{"PATT":"sexp"},"WRITE","END"]`, "1", ""},
		{"wrong_type", `[{"BEGIN":[0,0]},{"CONST":7},{"PATT":"array"},"WRITE","END"]`, "0", ""},
		{"tag", `[{"BEGIN":[0,0]},{"CONST":1},{"SEXP":["Box",1]},{"PATT":{"tag":{"name":"Box","length":1}}},"WRITE","END"]`, "1", ""},
		{"nullary_tag", `[{"BEGIN":[0,0]},{"SEXP":["Leaf",0]},{"PATT":{"tag":{"name":"Leaf","length":0}}},"WRITE","END"]`, "1", ""},
		{"wrong_tag", `[{"BEGIN":[0,0]},{"SEXP":["Leaf",0]},{"PATT":{"tag":{"name":"Box","length":0}}},"WRITE","END"]`, "0", ""},
		{"wrong_arity", `[{"BEGIN":[0,0]},{"SEXP":["Leaf",0]},{"PATT":{"tag":{"name":"Leaf","length":1}}},"WRITE","END"]`, "0", ""},
		{"tag_wrong_type", `[{"BEGIN":[0,0]},{"ARRAY":0},{"PATT":{"tag":{"name":"Leaf","length":0}}},"WRITE","END"]`, "0", ""},
		{"match_failure", `[{"BEGIN":[0,0]},{"CONST":7},"WRITE",{"ARRAY":0},"MF","END"]`, "", "ERROR: match failure on []"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMachine(t, tc.code)
			for range 2 {
				var out bytes.Buffer
				err := m.Run(strings.NewReader(""), &out)
				message := ""
				if err != nil {
					message = err.Error()
				}
				if message != tc.message || out.String() != tc.output {
					t.Fatalf("out=%q err=%q, want %q / %q", out.String(), message, tc.output, tc.message)
				}
			}
		})
	}
}

func TestNewInstructionUnderflow(t *testing.T) {
	for _, code := range []string{`[{"BEGIN":[0,0]},"DUP","END"]`, `[{"BEGIN":[0,0]},"DROP","END"]`, `[{"BEGIN":[0,0]},{"PATT":"int"},"END"]`, `[{"BEGIN":[0,0]},"MF","END"]`} {
		if _, err := NewStackMachine([]byte(code)); !errors.Is(err, errStack) {
			t.Fatalf("%s: verifier error=%v", code, err)
		}
		m := uncheckedMachine(t, code)
		if err := m.Run(strings.NewReader(""), &bytes.Buffer{}); err != errStack {
			t.Fatalf("%s: runtime error=%v", code, err)
		}
	}
}

func TestInvalidPatternInstructions(t *testing.T) {
	for _, operand := range []string{
		`null`, `1`, `[{"BEGIN":[0,0]},"END"]`, `"#int"`, `"unknown"`, `{}`, `{"tag":null}`,
		`{"tag":{"name":"Leaf"}}`, `{"tag":{"length":0}}`,
		`{"tag":{"name":"","length":0}}`, `{"tag":{"name":null,"length":0}}`,
		`{"tag":{"name":"Leaf","length":null}}`, `{"tag":{"name":"Leaf","length":-1}}`,
		`{"tag":{"name":"Leaf","length":1.5}}`, `{"tag":{"name":"Leaf","length":2147483648}}`,
		`{"tag":{"name":"Leaf","length":0,"extra":0}}`, `{"tag":{"name":"Leaf","length":0},"extra":0}`,
	} {
		if _, err := NewStackMachine([]byte(`[{"CONST":1},{"PATT":` + operand + `}]`)); err == nil {
			t.Fatalf("accepted PATT %s", operand)
		}
	}
}
