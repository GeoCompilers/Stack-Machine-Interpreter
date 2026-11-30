package stackmachine

import (
	"errors"
	"strings"
	"testing"
)

func TestStackVerification(t *testing.T) {
	for _, tc := range []struct{ name, code, message string }{
		{"empty", `[{"BEGIN":[0,0]},"END"]`, ""},
		{"jump_preserves_stack", `[{"BEGIN":[0,0]},{"CONST":7},{"JMP":"end"},"DROP","DROP",{"LABEL":"end"},"WRITE","END"]`, ""},
		{"terminal_failure", `[{"BEGIN":[0,0]},{"CONST":1},"MF","DROP","END"]`, ""},
		{"balanced_loop", `[{"BEGIN":[0,0]},{"LABEL":"loop"},"READ",{"JNZ":"loop"},"END"]`, ""},
		{"diamond", `[{"BEGIN":[0,0]},"READ",{"JZ":"else"},{"CONST":1},{"JMP":"end"},{"LABEL":"else"},{"CONST":2},{"LABEL":"end"},"WRITE","END"]`, ""},
		{"underflow", `[{"BEGIN":[0,0]},"WRITE","END"]`, "stack exhausted"},
		{"conditional_underflow", `[{"BEGIN":[0,0]},"READ",{"JZ":"end"},"DROP",{"LABEL":"end"},"END"]`, "stack exhausted"},
		{"jump_target_underflow", `[{"BEGIN":[0,0]},{"JMP":"end"},{"CONST":1},{"LABEL":"end"},"WRITE","END"]`, "stack exhausted"},
		{"conflicting_join", `[{"BEGIN":[0,0]},"READ",{"JZ":"end"},{"CONST":1},{"LABEL":"end"},"END"]`, "conflicting stack depths"},
		{"growing_loop", `[{"BEGIN":[0,0]},{"LABEL":"loop"},{"CONST":1},{"JMP":"loop"},"END"]`, "conflicting stack depths"},
		{"exit_join", `[{"BEGIN":[0,0]},"READ",{"JZ":"end"},{"CONST":1},{"JMP":"end"},{"LABEL":"end"},"END"]`, "conflicting stack depths"},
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
		`[{"BEGIN":[0,0]},"LENGTH","END"]`, `[{"BEGIN":[0,0]},{"CONST":1},"ELEM","END"]`, `[{"BEGIN":[0,0]},{"CONST":1},{"CONST":2},"SET","END"]`,
		`[{"BEGIN":[0,0]},{"CONST":1},{"BINOP":"+"},"END"]`, `[{"BEGIN":[0,0]},{"ARRAY":2147483647},"END"]`, `[{"BEGIN":[0,0]},{"SEXP":["Huge",2147483647]},"END"]`,
	} {
		if _, err := NewStackMachine([]byte(code)); !errors.Is(err, errStack) {
			t.Fatalf("%s: %v", code, err)
		}
	}
}
