package stackmachine

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestReferenceListing(t *testing.T) {
	data, err := os.ReadFile("../../tests/testdata/listing_reference.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			Name         string
			Instructions json.RawMessage
			Expected     string
		}
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Cases) != 9 {
		t.Fatalf("expected 9 cases, got %d", len(corpus.Cases))
	}
	for _, tc := range corpus.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			got, err := Listing(tc.Instructions)
			if err != nil || string(got) != tc.Expected {
				t.Fatalf("err=%v\ngot:\n%swant:\n%s", err, got, tc.Expected)
			}
		})
	}
}

func TestListingControlFlow(t *testing.T) {
	for _, tc := range []struct{ name, code, want string }{
		{"jump_keeps_depth", `[{"CONST":7},{"JMP":"end"},{"LABEL":"end"},"WRITE"]`, "JMP end                         --   1"},
		{"dead_code", `[{"JMP":"end"},"DROP",{"LABEL":"end"}]`, "DROP                            --   ?"},
		{"failure_terminal", `[{"CONST":7},"MF","DROP"]`, "MF                              --   0"},
		{"array_zero", `[{"ARRAY":0},"WRITE"]`, "ARRAY 0                         --   1"},
		{"consecutive_labels", `[{"LABEL":"one"},{"LABEL":"two"},{"CONST":7},"WRITE"]`, "one:                            \ntwo:                            CONST 7"},
		{"long_label", `[{"LABEL":"abcdefghijklmnopqrstuvwxyzabcdefghijk"},{"CONST":7}]`, "abcdefghijklmnopqrstuvwxyzabcdefghijk: CONST 7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Listing([]byte(tc.code))
			if err != nil || !strings.Contains(string(out), tc.want) {
				t.Fatalf("out=%q err=%v want %q", out, err, tc.want)
			}
		})
	}
	for _, code := range []string{`["WRITE"]`, `[{"JMP":"missing"}]`, `["invalid"]`, `["READ",{"JZ":"end"},{"CONST":1},{"LABEL":"end"}]`} {
		if listing, err := Listing([]byte(code)); err == nil || listing != nil {
			t.Fatalf("invalid code %s: listing=%s error=%v", code, listing, err)
		}
	}
}
