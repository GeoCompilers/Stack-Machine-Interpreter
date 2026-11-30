package stackmachine

import (
	"strings"
	"testing"
)

func TestListingControlFlow(t *testing.T) {
	for _, tc := range []struct{ name, code, want string }{
		{"arithmetic", `[{"BEGIN":[0,0]},{"CONST":1},{"CONST":2},{"BINOP":"+"},"WRITE","END"]`, `BINOP "+"`},
		{"string", `[{"BEGIN":[0,0]},{"STRING":"hello"},"WRITE","END"]`, `STRING "hello"`},
		{"sexp", `[{"BEGIN":[0,0]},{"SEXP":["Leaf",0]},"WRITE","END"]`, `SEXP "Leaf", 0`},
		{"type_pattern", `[{"BEGIN":[0,0]},{"CONST":1},{"PATT":"int"},"WRITE","END"]`, "PATT #int"},
		{"tag_pattern", `[{"BEGIN":[0,0]},{"SEXP":["Leaf",0]},{"PATT":{"tag":{"name":"Leaf","length":0}}},"WRITE","END"]`, `PATT TAG "Leaf", 0`},
		{"global", `[{"BEGIN":[0,0]},{"CONST":1},{"ST":{"Glob":"x"}},{"LD":{"Glob":"x"}},"WRITE","END"]`, `LD Glob("x")`},
		{"jump_keeps_depth", `[{"BEGIN":[0,0]},{"CONST":7},{"JMP":"end"},{"LABEL":"end"},"WRITE","END"]`, "JMP end                         --   1"},
		{"dead_code", `[{"BEGIN":[0,0]},{"JMP":"end"},"DROP",{"LABEL":"end"},"END"]`, "DROP                            --   ?"},
		{"failure_terminal", `[{"BEGIN":[0,0]},{"CONST":7},"MF","DROP","END"]`, "MF                              --   0"},
		{"array_zero", `[{"BEGIN":[0,0]},{"ARRAY":0},"WRITE","END"]`, "ARRAY 0                         --   1"},
		{"consecutive_labels", `[{"BEGIN":[0,0]},{"LABEL":"one"},{"LABEL":"two"},{"CONST":7},"WRITE","END"]`, "one:                            \ntwo:                            CONST 7"},
		{"long_label", `[{"BEGIN":[0,0]},{"LABEL":"abcdefghijklmnopqrstuvwxyzabcdefghijk"},{"CONST":7},"DROP","END"]`, "abcdefghijklmnopqrstuvwxyzabcdefghijk: CONST 7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Listing([]byte(tc.code))
			if err != nil || !strings.Contains(string(out), tc.want) {
				t.Fatalf("out=%q err=%v want %q", out, err, tc.want)
			}
		})
	}
	for _, code := range []string{`[{"BEGIN":[0,0]},"WRITE","END"]`, `[{"BEGIN":[0,0]},{"JMP":"missing"},"END"]`, `["invalid"]`, `[{"BEGIN":[0,0]},"READ",{"JZ":"end"},{"CONST":1},{"LABEL":"end"},"END"]`} {
		if listing, err := Listing([]byte(code)); err == nil || listing != nil {
			t.Fatalf("invalid code %s: listing=%s error=%v", code, listing, err)
		}
	}
}
