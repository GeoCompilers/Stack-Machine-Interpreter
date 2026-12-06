package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"stack-machine-interpreter/internal/stackmachine"
)

func fixture(t *testing.T, name, data string) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(filename, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return filename
}

func call(args ...string) (int, string, string) {
	var out, diagnostic bytes.Buffer
	status := run(args, &out, &diagnostic)
	return status, out.String(), diagnostic.String()
}

func TestCLICompilesASTToExecutableInstructions(t *testing.T) {
	ast := fixture(t, "program.json", `{"scope":{"decls":[{"name":"x","spec":"var"}],"body":{"seq":{"left":{"read":"x"},"right":{"write":{"binop":"-","left":{"var":"x"},"right":{"const":2}}}}}}}`)
	status, out, diagnostic := call("-code", ast)
	if status != 0 || diagnostic != "" {
		t.Fatalf("status=%d stderr=%q", status, diagnostic)
	}
	machine, err := stackmachine.NewStackMachine([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	var result, errors bytes.Buffer
	if err := machine.Run(strings.NewReader("42"), &result); err != nil || result.String() != "40" {
		t.Fatalf("output=%q err=%v stderr=%q", result.String(), err, errors.String())
	}
	target := filepath.Join(t.TempDir(), "code.json")
	status, fileOut, diagnostic := call("-code", ast, "-output", target)
	data, err := os.ReadFile(target)
	if status != 0 || fileOut != "" || diagnostic != "" || err != nil || string(data) != out {
		t.Fatalf("status=%d out=%q stderr=%q file=%q err=%v", status, fileOut, diagnostic, data, err)
	}
}

func TestCLIPreservesOutputOnInvalidAST(t *testing.T) {
	for _, ast := range []string{`{write(1);}`, `{"write":null}`, `{"write":{"string":null}}`} {
		for _, format := range []string{"json", "text", "arm64"} {
			code := fixture(t, "program.json", ast)
			target := fixture(t, "code.json", "preserved")
			status, out, diagnostic := call("-code", code, "-output", target, "-format", format)
			data, err := os.ReadFile(target)
			if status != 1 || out != "" || diagnostic == "" || err != nil || string(data) != "preserved" {
				t.Fatalf("AST=%s: status=%d out=%q stderr=%q file=%q err=%v", ast, status, out, diagnostic, data, err)
			}
		}
	}
}

func TestCLIListing(t *testing.T) {
	ast := fixture(t, "program.json", `{"write":{"binop":"+","left":{"const":1},"right":{"const":2}}}`)
	status, out, diagnostic := call("-code", ast, "-format", "text")
	if status != 0 || diagnostic != "" || !strings.Contains(out, "CONST 1                         --   1") ||
		!strings.Contains(out, "CONST 2                         --   2") || !strings.Contains(out, "BINOP \"+\"                       --   1") ||
		!strings.Contains(out, "WRITE                           --   0") {
		t.Fatalf("status=%d out=%q stderr=%q", status, out, diagnostic)
	}
	target := fixture(t, "listing.txt", "preserved")
	status, stdout, diagnostic := call("-code", ast, "-format", "text", "-output", target)
	data, err := os.ReadFile(target)
	if status != 0 || stdout != "" || diagnostic != "" || err != nil || string(data) != out {
		t.Fatalf("status=%d out=%q stderr=%q file=%q err=%v", status, stdout, diagnostic, data, err)
	}
	for _, format := range []string{"", "invalid", "TEXT"} {
		status, stdout, diagnostic = call("-code", ast, "-format", format, "-output", target)
		data, err = os.ReadFile(target)
		if status != 1 || stdout != "" || !strings.Contains(diagnostic, "format must be json, text or arm64") || err != nil || string(data) != out {
			t.Fatalf("invalid format %q: status=%d out=%q stderr=%q file=%q", format, status, stdout, diagnostic, data)
		}
	}
	var errors bytes.Buffer
	if status := run([]string{"-code", ast, "-format", "text"}, failingWriter{}, &errors); status != 1 {
		t.Fatalf("text writer failure status=%d", status)
	}
}

func TestCLIArgumentsAndIOErrors(t *testing.T) {
	ast := fixture(t, "program.json", `"skip"`)
	for _, args := range [][]string{
		{}, {ast}, {"-source", ast}, {"-output", "result"}, {"-code", ""},
		{"-code", ast, "extra"}, {"-code", filepath.Join(t.TempDir(), "missing")},
		{"-code", ast, "-output", t.TempDir()},
	} {
		status, out, diagnostic := call(args...)
		if status != 1 || out != "" || diagnostic == "" {
			t.Fatalf("args=%q: status=%d out=%q stderr=%q", args, status, out, diagnostic)
		}
	}
	status, out, diagnostic := call("--help")
	if status != 0 || !strings.Contains(out, "-code") || diagnostic != "" {
		t.Fatalf("help: status=%d out=%q stderr=%q", status, out, diagnostic)
	}
	var errors bytes.Buffer
	for _, args := range [][]string{{"-code", ast}, {"--help"}} {
		if status := run(args, failingWriter{}, &errors); status != 1 {
			t.Fatalf("writer failure status=%d", status)
		}
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, os.ErrPermission }

func TestCLIARM64GlobalAccessFromNestedScope(t *testing.T) {
	ast := fixture(t, "input.json", `{"scope":{"decls":[{"name":"x","spec":"var"}],"body":{"scope":{"decls":[],"body":{"assn":{"dst":"x","src":{"binop":"+","left":{"var":"x"},"right":{"const":3}}}}}}}}`)
	status, asm, diagnostic := call("-code", ast, "-format", "arm64")
	if status != 0 || diagnostic != "" || strings.Count(asm, "_l0_x: .long 0") != 1 ||
		strings.Count(asm, "_l0_x@PAGEOFF") != 3 {
		t.Fatalf("status=%d asm=%s diagnostic=%s", status, asm, diagnostic)
	}
	local := fixture(t, "local.json", `{"scope":{"decls":[{"name":"x","spec":"var"}],"body":{"scope":{"decls":[{"name":"x","spec":"var"}],"body":"skip"}}}}`)
	target := fixture(t, "program.s", "preserved")
	status, stdout, diagnostic := call("-code", local, "-format", "arm64", "-output", target)
	data, err := os.ReadFile(target)
	if status == 0 || stdout != "" || !strings.Contains(diagnostic, "unsupported location Loc") || err != nil || string(data) != "preserved" {
		t.Fatalf("status=%d stdout=%q diagnostic=%q file=%q err=%v", status, stdout, diagnostic, data, err)
	}
}
