package arm64

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGlobalSymbol(t *testing.T) {
	names := map[string]string{
		"x": "_l0_x", "main": "_l0_main", "a-b": "_l0_a_2db",
		"a_2db": "_l0_a_5f2db", "я": "_l0__d1_8f",
	}
	for name, want := range names {
		if got := globalSymbol(name); got != want {
			t.Errorf("symbol for %q = %s, want %s", name, got, want)
		}
	}
}

func TestGenerateUsesOneGlobalAndStackSlots(t *testing.T) {
	code := `[{"BEGIN":[0,0]},{"CONST":3},{"ST":{"Glob":"x"}},{"LD":{"Glob":"x"}},{"CONST":4},{"BINOP":"-"},{"ST":{"Glob":"x"}},"END"]`
	asm, err := Generate([]byte(code))
	if err != nil {
		t.Fatal(err)
	}
	output := string(asm)
	if strings.Count(output, "_l0_x: .long 0") != 1 ||
		!strings.Contains(output, "ldr w9, [sp, #0]\n    ldr w10, [sp, #4]\n    sub w9, w9, w10\n    str w9, [sp, #0]") {
		t.Fatal(output)
	}
}

// Link the unmodified generated main with a C destructor that observes globals
// after it returns. This checks execution without adding I/O to the L0 subset.
func runNative(t *testing.T, program []any, check string) error {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires native macOS ARM64")
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("requires clang")
	}
	code, err := json.Marshal(program)
	if err != nil {
		t.Fatal(err)
	}
	asm, err := Generate(code)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "program.s")
	harness := filepath.Join(dir, "check.c")
	binary := filepath.Join(dir, "program")
	if err := os.WriteFile(source, asm, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(harness, []byte(check), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(clang, source, harness, "-o", binary).CombinedOutput(); err != nil {
		t.Fatalf("clang: %v\n%s", err, output)
	}
	return exec.Command(binary).Run()
}

func TestNativeIntegerOperators(t *testing.T) {
	cases := []struct {
		op                string
		left, right, want int32
	}{
		{"+", 2147483647, 1, -2147483648}, {"-", -17, 5, -22}, {"*", -7, 6, -42},
		{"/", -17, 5, -3}, {"%", -17, 5, -2}, {"/", -2147483648, -1, -2147483648},
		{"%", -2147483648, -1, 0}, {"==", 5, 5, 1}, {"!=", 5, 5, 0},
		{"<", -1, 1, 1}, {"<=", 8, 8, 1}, {">", -2, 1, 0}, {">=", -3, -3, 1},
		{"&&", 2, 4, 1}, {"&&", 0, -4, 0}, {"!!", -8, 0, 1}, {"!!", 0, 0, 0},
	}
	program := []any{map[string]any{"BEGIN": []int{0, 0}}}
	var check strings.Builder
	check.WriteString("#include <stdlib.h>\n__attribute__((destructor)) static void check(void) {\n")
	for i, tc := range cases {
		name := fmt.Sprintf("r%d", i)
		program = append(program, map[string]int32{"CONST": tc.left}, map[string]int32{"CONST": tc.right},
			map[string]string{"BINOP": tc.op}, map[string]any{"ST": map[string]string{"Glob": name}})
		fmt.Fprintf(&check, "extern int l0_%s; if (l0_%s != (%d)) abort();\n", name, name, tc.want)
	}
	check.WriteString("}\n")
	if err := runNative(t, append(program, "END"), check.String()); err != nil {
		t.Fatal(err)
	}
}

func TestNativeDivisionByZero(t *testing.T) {
	for _, op := range []string{"/", "%"} {
		program := []any{map[string]any{"BEGIN": []int{0, 0}}, map[string]int{"CONST": 4}, map[string]int{"CONST": 0},
			map[string]string{"BINOP": op}, map[string]any{"ST": map[string]string{"Glob": "x"}}, "END"}
		err := runNative(t, program, "")
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
			t.Fatalf("%s zero: expected exit status 1, got %v", op, err)
		}
	}
}
