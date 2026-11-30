package stackmachine

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestSExpressionStackStorage(t *testing.T) {
	for _, test := range []struct{ name, code, output string }{
		{"preserve_lower_stack", `[{"BEGIN":[0,0]},{"CONST":99},{"CONST":1},{"CONST":2},{"SEXP":["Pair",2]},"WRITE","WRITE","END"]`, "Pair (1, 2), 99"},
		{"nullary_preserves_stack", `[{"BEGIN":[0,0]},{"CONST":7},{"SEXP":["Leaf",0]},"WRITE","WRITE","END"]`, "Leaf, 7"},
		{"copy_arguments", `[{"BEGIN":[0,0]},{"CONST":1},{"CONST":2},{"SEXP":["Pair",2]},{"ST":{"Glob":"x"}},{"CONST":99},{"CONST":100},{"SEXP":["Pair",2]},"WRITE",{"LD":{"Glob":"x"}},"WRITE","END"]`, "Pair (99, 100), Pair (1, 2)"},
		{"keep_argument_alias", `[{"BEGIN":[0,0]},{"CONST":1},{"ARRAY":1},{"ST":{"Glob":"a"}},{"LD":{"Glob":"a"}},{"SEXP":["Box",1]},"WRITE",{"LD":{"Glob":"a"}},{"CONST":0},{"CONST":9},"SET","END"]`, "Box ([9])"},
	} {
		t.Run(test.name, func(t *testing.T) {
			machine := newMachine(t, test.code)
			var out bytes.Buffer
			if err := machine.Run(strings.NewReader(""), &out); err != nil || out.String() != test.output {
				t.Fatalf("output=%q, error=%v; want %q", out.String(), err, test.output)
			}
		})
	}
}

func TestSExpressionUnderflow(t *testing.T) {
	for available := 0; available < 3; available++ {
		instructions := []any{map[string]any{"BEGIN": []int{0, 0}}}
		for i := 0; i < available; i++ {
			instructions = append(instructions, map[string]int{"CONST": i})
		}
		instructions = append(instructions, map[string]any{"SEXP": []any{"Triple", 3}}, "END")
		code, err := json.Marshal(instructions)
		if err != nil {
			t.Fatal(err)
		}
		machine := uncheckedMachine(t, string(code))
		if err := machine.Run(strings.NewReader(""), &bytes.Buffer{}); err != errStack {
			t.Fatalf("%d arguments: %v", available, err)
		}
	}
	machine := uncheckedMachine(t, `[{"BEGIN":[0,0]},{"SEXP":["Huge",2147483647]},"END"]`)
	if err := machine.Run(strings.NewReader(""), &bytes.Buffer{}); err != errStack {
		t.Fatalf("large count: %v", err)
	}
}

func TestInvalidSExpressionInstructions(t *testing.T) {
	for _, code := range []string{
		`[{"BEGIN":[0,0]},"SEXP","END"]`, `[{"BEGIN":[0,0]},{"SEXP":null},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":[]},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":"Pair"},"END"]`,
		`[{"BEGIN":[0,0]},{"SEXP":["Pair"]},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":["Pair",2,3]},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":{"name":"Pair","count":2}},"END"]`,
		`[{"BEGIN":[0,0]},{"SEXP":[null,0]},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":[1,0]},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":["",0]},"END"]`,
		`[{"BEGIN":[0,0]},{"SEXP":["Pair",null]},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":["Pair",-1]},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":["Pair",1.5]},"END"]`,
		`[{"BEGIN":[0,0]},{"SEXP":["Pair",2147483648]},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":["Pair","2"]},"END"]`,
		`[{"BEGIN":[0,0]},{"SEXP":["Pair",true]},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":["Pair",{}]},"END"]`,
		`[{"BEGIN":[0,0]},{"SEXP":["A",0],"SEXP":["B",0]},"END"]`,
	} {
		t.Run(code, func(t *testing.T) {
			if _, err := NewStackMachine([]byte(code)); err == nil {
				t.Fatalf("accepted invalid instruction: %s", code)
			}
		})
	}
}
