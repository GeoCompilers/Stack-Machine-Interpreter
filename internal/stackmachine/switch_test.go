package stackmachine

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestPatternAndScopeInstructions(t *testing.T) {
	for _, tc := range []struct{ name, code, output, message string }{
		{"duplicate_alias", `[{"STRING":"a"},"DUP",{"CONST":0},{"CONST":90},"SET","WRITE"]`, "Z", ""},
		{"drop", `[{"CONST":1},{"CONST":2},"DROP","WRITE"]`, "1", ""},
		{"int", `[{"CONST":7},{"PATT":"int"},"WRITE"]`, "1", ""},
		{"string", `[{"STRING":""},{"PATT":"string"},"WRITE"]`, "1", ""},
		{"array", `[{"ARRAY":0},{"PATT":"array"},"WRITE"]`, "1", ""},
		{"sexp", `[{"SEXP":["Leaf",0]},{"PATT":"sexp"},"WRITE"]`, "1", ""},
		{"wrong_type", `[{"CONST":7},{"PATT":"array"},"WRITE"]`, "0", ""},
		{"tag", `[{"CONST":1},{"SEXP":["Box",1]},{"PATT":{"tag":{"name":"Box","length":1}}},"WRITE"]`, "1", ""},
		{"nullary_tag", `[{"SEXP":["Leaf",0]},{"PATT":{"tag":{"name":"Leaf","length":0}}},"WRITE"]`, "1", ""},
		{"wrong_tag", `[{"SEXP":["Leaf",0]},{"PATT":{"tag":{"name":"Box","length":0}}},"WRITE"]`, "0", ""},
		{"wrong_arity", `[{"SEXP":["Leaf",0]},{"PATT":{"tag":{"name":"Leaf","length":1}}},"WRITE"]`, "0", ""},
		{"tag_wrong_type", `[{"ARRAY":0},{"PATT":{"tag":{"name":"Leaf","length":0}}},"WRITE"]`, "0", ""},
		{"shadow", `[{"CONST":9},{"ST":"x"},"SCOPE",{"CONST":1},{"ST":"x"},"ENTER",{"CONST":2},{"ST":"x"},{"LD":"x"},"WRITE","LEAVE",{"LD":"x"},"WRITE"]`, "2; 9", ""},
		{"external_and_new", `[{"CONST":9},{"ST":"x"},"SCOPE","ENTER",{"CONST":1},{"ST":"x"},{"CONST":2},{"ST":"y"},"LEAVE",{"LD":"x"},"WRITE",{"LD":"y"},"WRITE"]`, "1; 2", ""},
		{"nested", `[{"CONST":9},{"ST":"x"},"SCOPE",{"CONST":1},{"ST":"x"},"ENTER","SCOPE",{"CONST":2},{"ST":"x"},"ENTER",{"LD":"x"},"WRITE","LEAVE",{"LD":"x"},"WRITE","LEAVE",{"LD":"x"},"WRITE"]`, "2; 1; 9", ""},
		{"removed", `["SCOPE",{"CONST":1},{"ST":"x"},"ENTER","LEAVE",{"LD":"x"},"WRITE"]`, "", `ERROR: variable "x" is undefined`},
		{"isolated_preparation", `[{"CONST":1},{"ST":"x"},"SCOPE",{"LD":"x"},"WRITE"]`, "", `ERROR: variable "x" is undefined`},
		{"no_prepared_scope", `["ENTER"]`, "", "ERROR: no prepared scope"},
		{"no_scope", `["LEAVE","LEAVE"]`, "", "ERROR: scope exhausted"},
		{"match_failure", `[{"CONST":7},"WRITE",{"ARRAY":0},"MF"]`, "", "ERROR: match failure on []"},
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
	for _, code := range []string{`["DUP"]`, `["DROP"]`, `[{"PATT":"int"}]`, `["MF"]`} {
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
		`null`, `1`, `[]`, `"#int"`, `"unknown"`, `{}`, `{"tag":null}`,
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

func TestScopeResetAfterFailure(t *testing.T) {
	m := newMachine(t, `["READ",{"JZ":"second"},"SCOPE",{"CONST":7},{"ST":"local"},"ENTER",{"LD":"missing"},"DROP","LEAVE",{"JMP":"end"},{"LABEL":"second"},{"LD":"local"},"WRITE",{"LABEL":"end"}]`)
	for _, input := range []string{"1", "0"} {
		var out bytes.Buffer
		err := m.Run(strings.NewReader(input), &out)
		want := `ERROR: variable "missing" is undefined`
		if input == "0" {
			want = `ERROR: variable "local" is undefined`
		}
		if err == nil || err.Error() != want || out.Len() != 0 {
			t.Fatalf("input=%s out=%q err=%v", input, out.String(), err)
		}
	}
}
