package compiler_test

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"stack-machine-interpreter/internal/compiler"
	"stack-machine-interpreter/internal/stackmachine"
)

func TestCompiledFunctionsCorpus(t *testing.T) {
	data, err := os.ReadFile("../../tests/testdata/functions_reference.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			Name     string
			Program  json.RawMessage
			Input    string
			Expected struct{ Output, Message string }
		}
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	excluded := map[string]bool{}
	for _, name := range []string{"return_function", "function_argument", "function_alias", "function_in_array", "function_in_sexp", "function_print", "function_equality", "call_switch_binding"} {
		excluded[name] = true
	}
	count := 0
	for _, tc := range corpus.Cases {
		if tc.Name == "language_reference_first_branch" {
			t.Run(tc.Name, func(t *testing.T) {
				if _, err := compiler.Compile(tc.Program); err == nil {
					t.Fatal("undefined name in an unreachable branch was accepted")
				}
			})
			continue
		}
		if tc.Expected.Message != "" || excluded[tc.Name] {
			continue
		}
		count++
		t.Run(tc.Name, func(t *testing.T) {
			code, err := compiler.Compile(tc.Program)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(code, []byte(`"SCOPE"`)) || bytes.Contains(code, []byte(`"ENTER"`)) || bytes.Contains(code, []byte(`"LEAVE"`)) {
				t.Fatal("runtime scope instruction generated")
			}
			m, err := stackmachine.NewStackMachine(code)
			if err != nil {
				t.Fatalf("%v\n%s", err, code)
			}
			want := tc.Expected.Output
			if tc.Name == "dynamic_scope" {
				want = "1"
			}
			for range 2 {
				var out bytes.Buffer
				if err := m.Run(strings.NewReader(tc.Input), &out); err != nil {
					t.Fatal(err)
				}
				if out.String() != want {
					t.Fatalf("got %q, want %q", out.String(), want)
				}
			}
			if _, err := compiler.CompileListing(tc.Program); err != nil {
				t.Fatal(err)
			}
		})
	}
	if count < 100 {
		t.Fatalf("only %d cases", count)
	}
}

func TestCompiledFunctionsStaticErrors(t *testing.T) {
	cases := []string{
		`{"assn":{"dst":"x","src":{"const":1}}}`,
		`{"write":{"var":"x"}}`,
		`{"scope":{"decls":[],"body":{"write":{"var":"missing"}}}}`,
		`{"return":""}`,
		`{"scope":{"decls":[{"name":"f","spec":{"fun":{"args":[],"body":{"write":{"var":"missing"}}}}}],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"f","spec":{"fun":{"args":["x"],"body":"skip"}}}],"body":{"call":{"fun":"f","args":[]}}}}`,
		`{"scope":{"decls":[{"name":"f","spec":{"fun":{"args":[],"body":"skip"}}}],"body":{"write":{"var":"f"}}}}`,
		`{"scope":{"decls":[],"body":{"scope":{"decls":[{"name":"b","spec":"var"},{"name":"f","spec":{"fun":{"args":[],"body":{"return":{"expr":{"var":"b"}}}}}}],"body":"skip"}}}}`,
	}
	for _, ast := range cases {
		t.Run(ast, func(t *testing.T) {
			code, err := compiler.Compile([]byte(ast))
			if err == nil || code != nil {
				t.Fatalf("code=%s err=%v", code, err)
			}
		})
	}
}

func TestCompiledFunctionsLocalSlotReuse(t *testing.T) {
	ast := []byte(`{"scope":{"decls":[],"body":{"seq":{"left":{"scope":{"decls":[{"name":"x","spec":"var"}],"body":{"assn":{"dst":"x","src":{"const":9}}}}},"right":{"scope":{"decls":[{"name":"y","spec":"var"}],"body":{"write":{"var":"y"}}}}}}}}`)
	code, err := compiler.Compile(ast)
	if err != nil {
		t.Fatal(err)
	}
	var instructions []json.RawMessage
	if err := json.Unmarshal(code, &instructions); err != nil {
		t.Fatal(err)
	}
	var first struct {
		Begin []int `json:"BEGIN"`
	}
	if err := json.Unmarshal(instructions[0], &first); err != nil {
		t.Fatal(err)
	}
	if len(first.Begin) != 2 || first.Begin[1] != 1 {
		t.Fatalf("expected one reusable local slot, got %s", instructions[0])
	}
	m, err := stackmachine.NewStackMachine(code)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := m.Run(strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "0" {
		t.Fatalf("local slot was not initialized on entering a block: %q", out.String())
	}
}
