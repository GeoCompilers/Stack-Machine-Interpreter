package arm64

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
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

func TestBranchLabel(t *testing.T) {
	for name, want := range map[string]symbol{
		"L_while_cond_5": "L_while_cond_5", "L_else_3": "L_else_3",
		"x0": `"x0"`, "loop / начало": `"loop / начало"`,
		"_main": `"Lsm$_main"`, "_l0_x": `"Lsm$_l0_x"`, "Ldiv_7": `"Lsm$Ldiv_7"`,
		"Lskip_7": `"Lsm$Lskip_7"`, "Lsm$7": "Lsm$7", "bad\nlabel": "Lsm$7",
	} {
		if got := branchLabel(name, 7); got != want {
			t.Errorf("branchLabel(%q) = %q, want %q", name, got, want)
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
	code, err := json.Marshal(program)
	if err != nil {
		t.Fatal(err)
	}
	asm, err := Generate(code)
	if err != nil {
		t.Fatal(err)
	}
	return runAssembly(t, asm, check)
}

func runAssembly(t *testing.T, asm []byte, check string) error {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires native macOS ARM64")
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("requires clang")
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
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, binary).Run()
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

// Keep an accumulator live beneath the condition on both sides of each jump.
// The backward jump loops for n=2 and n=1; JZ exits with 40+2+1 on the stack.
func TestControlFlow(t *testing.T) {
	code := []byte(`[
		{"BEGIN":[0,0]}, {"CONST":2}, {"ST":{"Glob":"n"}}, {"CONST":40},
		{"LABEL":"loop / начало"}, {"LD":{"Glob":"n"}}, {"JZ":"L_end_1"},
		{"LD":{"Glob":"n"}}, {"BINOP":"+"},
		{"LD":{"Glob":"n"}}, {"CONST":1}, {"BINOP":"-"}, {"ST":{"Glob":"n"}},
		{"CONST":-1}, {"JNZ":"loop / начало"},
		{"CONST":1}, {"BINOP":"+"},
		{"LABEL":"L_end_1"}, {"CONST":0}, {"JNZ":"wrong"}, {"JMP":"L_save_2"},
		{"LABEL":"wrong"}, {"CONST":1}, {"BINOP":"+"},
		{"LABEL":"L_save_2"}, {"JMP":"_main"}, {"LABEL":"_main"},
		{"LABEL":"also save"}, {"ST":{"Glob":"result"}}, "END"
	]`)
	asm, err := Generate(code)
	if err != nil {
		t.Fatal(err)
	}
	for _, branch := range []string{"cbz w9, L_end_1", "L_end_1:", `cbnz w9, "loop / начало"`, `"loop / начало":`, "b L_save_2", "L_save_2:"} {
		if !strings.Contains(string(asm), branch) {
			t.Fatalf("missing %q in assembly:\n%s", branch, asm)
		}
	}
	t.Run("native", func(t *testing.T) {
		check := `#include <assert.h>
extern int l0_result, l0_n;
__attribute__((destructor)) static void check(void) { assert(l0_result == 43 && l0_n == 0); }`
		if err := runAssembly(t, asm, check); err != nil {
			t.Fatal(err)
		}
	})
}

func TestFarConditionalBranches(t *testing.T) {
	var p assemblyProgram
	const start, end symbol = "Lstart", "Lend"
	p.bind(start)
	p.emit(opMov, w9, immediate(0))
	p.emit(opCbz, w9, end)
	// If the forward branch falls through, the binary must report failure.
	p.emit(opMov, w0, immediate(1))
	p.emit(opRet)
	// Pad the gap past the signed 19-bit instruction displacement.
	for range 1 << 18 {
		p.emit("nop")
	}
	p.bind(end)
	p.emit(opCbnz, w9, start)
	p.emit(opMov, w0, immediate(0))
	p.emit(opRet)
	p.expandLongBranches()
	if p.instructions[1].opcode != opCbnz || p.instructions[4].opcode != opBr ||
		p.instructions[len(p.instructions)-6].opcode != opCbz {
		t.Fatal("expected long conditional branches in both directions")
	}
	t.Run("native", func(t *testing.T) {
		if err := runAssembly(t, p.render(), ""); err != nil {
			t.Fatal(err)
		}
	})
}
