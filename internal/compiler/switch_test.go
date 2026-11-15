package compiler_test

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"stack-machine-interpreter/internal/compiler"
	"stack-machine-interpreter/internal/interpreter"
	"stack-machine-interpreter/internal/stackmachine"
)

type switchResult struct{ Output, Message string }

func TestSwitchSMReference(t *testing.T) {
	data, err := os.ReadFile("../../tests/testdata/switch_sm_reference.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			Name                  string
			Program, Instructions json.RawMessage
			Input                 string
			Expected              switchResult
			InstructionExpected   *switchResult
		}
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Cases) != 54 {
		t.Fatalf("expected 54 cases, got %d", len(corpus.Cases))
	}
	for _, tc := range corpus.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			code, err := compiler.Compile(tc.Program)
			if err != nil {
				t.Fatal(err)
			}
			for _, path := range []struct {
				name string
				code []byte
				want switchResult
			}{{"compiled", code, tc.Expected}, {"reference_instructions", tc.Instructions, tc.Expected}} {
				t.Run(path.name, func(t *testing.T) {
					want := path.want
					if path.name == "reference_instructions" && tc.InstructionExpected != nil {
						want = *tc.InstructionExpected
					}
					m, err := stackmachine.NewStackMachine(path.code)
					if err != nil {
						t.Fatal(err)
					}
					for range 2 {
						var out bytes.Buffer
						err := m.Run(strings.NewReader(tc.Input), &out)
						checkSwitchResult(t, out.String(), err, want)
					}
				})
			}
			var out bytes.Buffer
			err = interpreter.Run(tc.Program, strings.NewReader(tc.Input), &out)
			checkSwitchResult(t, out.String(), err, tc.Expected)
		})
	}
}

func checkSwitchResult(t *testing.T, output string, err error, want switchResult) {
	t.Helper()
	message := ""
	if err != nil {
		message = err.Error()
	}
	if output != want.Output || message != want.Message {
		t.Fatalf("out=%q err=%q, want %q / %q", output, message, want.Output, want.Message)
	}
}

func TestInvalidSwitchAST(t *testing.T) {
	for _, payload := range []string{
		`null`, `{}`, `{"scrutinee":{"const":1}}`, `{"branches":[]}`,
		`{"scrutinee":null,"branches":[{"pattern":1,"branch":"skip"}]}`,
		`{"scrutinee":{"const":1},"branches":[]}`, `{"scrutinee":{"const":1},"branches":null}`,
		`{"scrutinee":{"const":1},"branches":{}}`, `{"scrutinee":{"const":1},"branches":[null]}`,
		`{"scrutinee":{"const":1},"branches":[{"pattern":1}]}`,
		`{"scrutinee":{"const":1},"branches":[{"branch":"skip"}]}`,
		`{"scrutinee":{"const":1},"branches":[{"pattern":null,"branch":"skip"}]}`,
		`{"scrutinee":{"const":1},"branches":[{"pattern":1,"branch":null}]}`,
		`{"scrutinee":{"const":1},"branches":[{"pattern":1,"branch":"skip","extra":0}]}`,
		`{"scrutinee":{"const":1},"branches":[{"pattern":1,"branch":"skip"}],"extra":0}`,
		`{"scrutinee":{"const":1},"branches":[{"pattern":{"wildcard":[]},"branch":"skip"},{"pattern":null,"branch":"skip"}]}`,
		`{"scrutinee":{"const":1},"branches":[{"pattern":{"wildcard":[]},"branch":"skip"},{"pattern":1,"branch":{"unknown":0}}]}`,
	} {
		if code, err := compiler.Compile([]byte(`{"switch":` + payload + `}`)); err == nil || code != nil {
			t.Fatalf("accepted %s: code=%s err=%v", payload, code, err)
		}
	}
}
