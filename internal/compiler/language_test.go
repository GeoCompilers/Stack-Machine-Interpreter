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

func TestLanguageCases(t *testing.T) {
	data, err := os.ReadFile("../../tests/testdata/language_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			Name                   string
			Program                json.RawMessage
			Input, Output, Message string
			CompileError           bool `json:"compile_error"`
		}
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Cases) == 0 {
		t.Fatal("empty corpus")
	}
	for _, tc := range corpus.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			code, err := compiler.Compile(tc.Program)
			if tc.CompileError {
				if err == nil || code != nil || !strings.Contains(err.Error(), "compile: undefined variable") {
					t.Fatalf("expected static error, got code=%s err=%v", code, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			m, err := stackmachine.NewStackMachine(code)
			if err != nil {
				t.Fatal(err)
			}
			for _, route := range []string{"compiled", "interpreted"} {
				t.Run(route, func(t *testing.T) {
					for range 2 {
						var out bytes.Buffer
						if route == "compiled" {
							err = m.Run(strings.NewReader(tc.Input), &out)
						} else {
							err = interpreter.Run(tc.Program, strings.NewReader(tc.Input), &out)
						}
						message := ""
						if err != nil {
							message = err.Error()
						}
						if out.String() != tc.Output || message != tc.Message {
							t.Fatalf("got %q / %q, want %q / %q", out.String(), message, tc.Output, tc.Message)
						}
					}
				})
			}
		})
	}
}
