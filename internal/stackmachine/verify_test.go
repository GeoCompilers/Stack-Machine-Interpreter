package stackmachine

import (
	"errors"
	"strings"
	"testing"
)

func TestStackVerification(t *testing.T) {
	for _, tc := range []struct{ name, code, message string }{
		{"empty", `[]`, ""},
		{"jump_preserves_stack", `[{"CONST":7},{"JMP":"end"},"DROP","DROP",{"LABEL":"end"},"WRITE"]`, ""},
		{"terminal_failure", `[{"CONST":1},"MF","DROP"]`, ""},
		{"balanced_loop", `[{"LABEL":"loop"},"READ",{"JNZ":"loop"}]`, ""},
		{"diamond", `["READ",{"JZ":"else"},{"CONST":1},{"JMP":"end"},{"LABEL":"else"},{"CONST":2},{"LABEL":"end"},"WRITE"]`, ""},
		{"underflow", `["WRITE"]`, "stack exhausted"},
		{"conditional_underflow", `["READ",{"JZ":"end"},"DROP",{"LABEL":"end"}]`, "stack exhausted"},
		{"jump_target_underflow", `[{"JMP":"end"},{"CONST":1},{"LABEL":"end"},"WRITE"]`, "stack exhausted"},
		{"conflicting_join", `["READ",{"JZ":"end"},{"CONST":1},{"LABEL":"end"}]`, "conflicting stack depths"},
		{"growing_loop", `[{"LABEL":"loop"},{"CONST":1},{"JMP":"loop"}]`, "conflicting stack depths"},
		{"exit_join", `["READ",{"JZ":"end"},{"CONST":1},{"JMP":"end"},{"LABEL":"end"}]`, "conflicting stack depths"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewStackMachine([]byte(tc.code))
			if tc.message == "" && err != nil || tc.message != "" && (err == nil || !strings.Contains(err.Error(), tc.message)) {
				t.Fatalf("err=%v, want %q", err, tc.message)
			}
		})
	}
}

func TestVerifierAggregateUnderflow(t *testing.T) {
	for _, code := range []string{
		`["LENGTH"]`, `[{"CONST":1},"ELEM"]`, `[{"CONST":1},{"CONST":2},"SET"]`,
		`[{"CONST":1},{"BINOP":"+"}]`, `[{"ARRAY":2147483647}]`, `[{"SEXP":["Huge",2147483647]}]`,
	} {
		if _, err := NewStackMachine([]byte(code)); !errors.Is(err, errStack) {
			t.Fatalf("%s: %v", code, err)
		}
	}
}
