package interpreter

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"stack-machine-interpreter/internal/runtime"
)

func TestFunctionsReference(t *testing.T) {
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
	if len(corpus.Cases) < 200 {
		t.Fatalf("incomplete reference corpus: %d cases", len(corpus.Cases))
	}
	for _, tc := range corpus.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			for range 2 {
				var out bytes.Buffer
				err := Run(tc.Program, strings.NewReader(tc.Input), &out)
				message := ""
				if err != nil {
					message = err.Error()
				}
				if out.String() != tc.Expected.Output || message != tc.Expected.Message {
					t.Fatalf("out=%q err=%q, want %q / %q", out.String(), message, tc.Expected.Output, tc.Expected.Message)
				}
			}
		})
	}
}

func TestInvalidFunctionAST(t *testing.T) {
	for _, invalid := range []string{
		`{"scope":null}`, `{"scope":{}}`, `{"scope":{"decls":null,"body":"skip"}}`,
		`{"scope":{"decls":{},"body":"skip"}}`, `{"scope":{"decls":[],"body":null}}`,
		`{"scope":{"decls":[null],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"x"}],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"","spec":"var"}],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"x","spec":null}],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"x","spec":"unknown"}],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"x","spec":{"fun":null}}],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"x","spec":{"fun":{"args":null,"body":"skip"}}}],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"x","spec":{"fun":{"args":[1],"body":"skip"}}}],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"x","spec":{"fun":{"args":[""],"body":"skip"}}}],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"x","spec":{"fun":{"args":[],"body":{"unknown":1}}}}],"body":"skip"}}`,
		`{"scope":{"decls":[{"name":"x","spec":{"fun":{"args":[]}}}],"body":"skip"}}`,
		`{"call":null}`, `{"call":{}}`, `{"call":{"fun":"f","args":null}}`,
		`{"call":{"fun":"","args":[]}}`, `{"call":{"fun":{"var":"f"},"args":[]}}`,
		`{"call":{"fun":"f","args":[null]}}`, `{"call":{"fun":"f","args":[],"extra":1}}`,
		`{"write":{"call":{"fun":"f","args":null}}}`, `{"write":{"call":{},"extra":1}}`,
		`{"return":null}`, `{"return":"x"}`, `{"return":{}}`, `{"return":{"expr":null}}`,
		`{"return":{"expr":{"const":1},"extra":1}}`,
	} {
		t.Run(invalid, func(t *testing.T) {
			// Even an invalid, uncalled function body must fail before pending output.
			program := []byte(`{"seq":{"left":{"write":{"const":7}},"right":` + invalid + `}}`)
			var out bytes.Buffer
			err := Run(program, strings.NewReader(""), &out)
			if err == nil || !strings.HasPrefix(err.Error(), "AST:") || out.Len() != 0 {
				t.Fatalf("out=%q err=%v", out.String(), err)
			}
		})
	}
}

func TestCallRestoresEnvironmentOnError(t *testing.T) {
	env := newEnvironment(nil)
	env.declare("outside", int32(1))
	env.declare("f", &functionValue{args: []string{"parameter"}, body: &statement{
		kind: "scope", decls: []declaration{{name: "local"}}, first: &statement{
			kind: "seq", first: &statement{kind: "assn", name: "outside", value: &expression{kind: "const", number: 2}},
			second: &statement{kind: "switch", value: &expression{kind: "const", number: 3}, branches: []switchBranch{{
				pattern: &runtime.Pattern{Kind: "bind", Text: "binding", Inner: &runtime.Pattern{Kind: "wildcard"}},
				body:    &statement{kind: "write", value: &expression{kind: "var", text: "missing"}},
			}}},
		},
	}})
	m := machine{env: env}
	_, err := m.invoke(&call{name: "f", args: []*expression{{kind: "const", number: 7}}})
	if err == nil || err.Error() != `ERROR: variable "missing" is undefined` {
		t.Fatalf("error=%v", err)
	}
	if m.env != env || m.frame != nil {
		t.Fatal("call environment leaked")
	}
	if env.variables["outside"] != int32(2) {
		t.Fatal("outer assignment was rolled back")
	}
	for _, name := range []string{"parameter", "local", "binding", "_"} {
		if _, err := env.lookup(name); err == nil {
			t.Fatalf("%s leaked", name)
		}
	}
}

func TestDeepReturnRestoresCaller(t *testing.T) {
	body := &statement{kind: "return", value: &expression{kind: "const", number: 7}}
	for range 100 {
		body = &statement{kind: "scope", decls: []declaration{{name: "local"}}, first: body}
	}
	env := newEnvironment(nil)
	env.declare("f", &functionValue{body: body})
	m := machine{env: env}
	for range 2 {
		value, err := m.invoke(&call{name: "f"})
		if err != nil || value != int32(7) || m.env != env || m.frame != nil {
			t.Fatalf("value=%v error=%v", value, err)
		}
	}
}
