package stackmachine

import (
	"bytes"
	"strings"
	"testing"
)

func TestFunctionActivation(t *testing.T) {
	// The caller keeps 10 below arguments. BEGIN pops the first argument first.
	code := []byte(`[{"BEGIN":[0,0]},{"CONST":10},{"CONST":2},{"CONST":7},{"CALL":"sub"},{"BINOP":"+"},"WRITE","END",{"LABEL":"sub"},{"BEGIN":[2,1]},{"LD":{"Arg":0}},{"LD":{"Arg":1}},{"BINOP":"-"},{"ST":{"Loc":0}},{"LD":{"Loc":0}},"END"]`)
	m, err := NewStackMachine(code)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		var out bytes.Buffer
		if err := m.Run(strings.NewReader(""), &out); err != nil {
			t.Fatal(err)
		}
		if out.String() != "15" {
			t.Fatalf("output=%q", out.String())
		}
	}
	listing, err := Listing(code)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"BEGIN 2, 1", "LD Arg(0)", "ST Loc(0)", "CALL sub"} {
		if !bytes.Contains(listing, []byte(text)) {
			t.Fatalf("missing %q in %s", text, listing)
		}
	}
}

func TestInvalidFunctionBytecode(t *testing.T) {
	for _, code := range []string{
		`[{"BEGIN":[null,0]},"END"]`,
		`[{"BEGIN":[0,-1]},"END"]`,
		`[{"BEGIN":[0,0]},{"LD":{"Loc":0}},"DROP","END"]`,
		`[{"BEGIN":[0,0]},{"LD":{"Arg":0}},"DROP","END"]`,
		`[{"BEGIN":[0,0]},{"CALL":"f"},"DROP","END",{"LABEL":"f"},"END"]`,
		`[{"BEGIN":[0,0]},{"CALL":"f"},"DROP","END",{"LABEL":"f"},{"BEGIN":[1,0]},{"CONST":1},"END"]`,
		`[{"BEGIN":[0,0]},"END",{"LABEL":"f"},{"BEGIN":[0,0]},"END"]`,
		`[{"BEGIN":[0,0]},"END",{"LABEL":"f"},{"BEGIN":[0,0]},{"CONST":1}]`,
		`[{"BEGIN":[0,0]},{"JMP":"f"},"END",{"LABEL":"f"},{"BEGIN":[0,0]},{"CONST":1},"END"]`,
		`[{"BEGIN":[0,0]},{"LD":{"Loc":null}},"DROP","END"]`,
	} {
		t.Run(code, func(t *testing.T) {
			if _, err := NewStackMachine([]byte(code)); err == nil {
				t.Fatal("invalid bytecode accepted")
			}
			if _, err := Listing([]byte(code)); err == nil {
				t.Fatal("invalid listing accepted")
			}
		})
	}
}
