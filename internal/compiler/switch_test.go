package compiler_test

import (
	"testing"

	"stack-machine-interpreter/internal/compiler"
)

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
