package stackmachine

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
)

func TestInvalidPrograms(t *testing.T) {
	programs := []string{
		`[]`,
		`["READ","WRITE"]`,
		`[{"BEGIN":[0,0]},{"LD":"x"},"WRITE","END"]`,
		`[{"BEGIN":[0,0]},{"CONST":1},{"ST":"x"},"END"]`,
		`[{"BEGIN":[0,0]},"SCOPE","END"]`,
		`[{"BEGIN":[0,0]},"ENTER","END"]`,
		`[{"BEGIN":[0,0]},"LEAVE","END"]`,
		`[{"BEGIN":[0,0]},{"LD":{"Glob":""}},"END"]`, `[{"BEGIN":[0,0]},{"ST":{"Glob":""}},"END"]`, `[{"BEGIN":[0,0]},{"LABEL":""},"END"]`,
		`[{"BEGIN":[0,0]},{"JMP":""},"END"]`, `[{"BEGIN":[0,0]},{"JZ":""},"END"]`, `[{"BEGIN":[0,0]},{"JNZ":""},"END"]`,
		`[{"BEGIN":[0,0]},{"CONST":null},"END"]`, `[{"BEGIN":[0,0]},{"LD":null},"END"]`, `[{"BEGIN":[0,0]},{"CONST":1,"CONST":2},"END"]`,
		`[{"BEGIN":[0,0]},{"LABEL":"same"},{"LABEL":"same"},"END"]`,
		`[{"BEGIN":[0,0]},{"CONST":1},{"JZ":"missing"},"END"]`,
		`[{"BEGIN":[0,0]},{"JMP":"end"},"INVALID",{"LABEL":"end"},"END"]`,
	}
	for _, program := range programs {
		t.Run(program, func(t *testing.T) {
			if _, err := NewStackMachine([]byte(program)); err == nil {
				t.Fatal("expected invalid program error")
			}
		})
	}
}

func TestRepeatedRun(t *testing.T) {
	machine := newMachine(t, `[{"BEGIN":[0,0]},"READ",{"ST":{"Glob":"x"}},{"LD":{"Glob":"x"}},"WRITE","END"]`)
	for _, value := range []int32{7, -3} {
		var stdout bytes.Buffer
		if err := machine.Run(strings.NewReader(strconv.Itoa(int(value))), &stdout); err != nil {
			t.Fatal(err)
		}
		expected := "7"
		if value == -3 {
			expected = "-3"
		}
		if stdout.String() != expected {
			t.Fatalf("stdout=%q", stdout.String())
		}
	}
}

func TestRunClearsState(t *testing.T) {
	cases := []struct {
		name        string
		program     string
		firstError  bool
		secondError string
	}{
		{"stack", `[{"BEGIN":[0,0]},"READ",{"JZ":"reuse"},{"CONST":9},{"JMP":"end"},{"LABEL":"reuse"},"WRITE",{"LABEL":"end"},"END"]`, false, "ERROR: stack exhausted"},
		{"memory", `[{"BEGIN":[0,0]},"READ",{"JZ":"reuse"},{"CONST":9},{"ST":{"Glob":"x"}},{"JMP":"end"},{"LABEL":"reuse"},{"LD":{"Glob":"x"}},"WRITE",{"LABEL":"end"},"END"]`, false, "is undefined"},
		{"after_failure", `[{"BEGIN":[0,0]},"READ",{"JZ":"reuse"},{"CONST":9},{"ST":{"Glob":"x"}},"READ",{"LABEL":"reuse"},{"LD":{"Glob":"x"}},"WRITE","END"]`, true, "is undefined"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			machine := uncheckedMachine(t, tc.program)
			if err := machine.Run(strings.NewReader("1"), io.Discard); (err != nil) != tc.firstError {
				t.Fatalf("first run: %v", err)
			}
			var stdout bytes.Buffer
			err := machine.Run(strings.NewReader("0"), &stdout)
			if err == nil || !strings.Contains(err.Error(), tc.secondError) {
				t.Fatalf("second run: %v", err)
			}
			if stdout.Len() != 0 {
				t.Fatalf("stdout=%q", stdout.String())
			}
		})
	}
}

type failingWriter struct {
	err error
}

func (w failingWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestOutputWriterFailure(t *testing.T) {
	failure := errors.New("output unavailable")
	for _, tc := range []struct {
		name   string
		writer io.Writer
		want   error
	}{
		{"failure", failingWriter{failure}, failure},
		{"short_write", failingWriter{}, io.ErrShortWrite},
	} {
		t.Run(tc.name, func(t *testing.T) {
			machine := newMachine(t, `[{"BEGIN":[0,0]},{"CONST":1},"WRITE","END"]`)
			err := machine.Run(strings.NewReader(""), tc.writer)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestInputReaderFailure(t *testing.T) {
	failure := errors.New("input unavailable")
	machine := newMachine(t, `[{"BEGIN":[0,0]},"END"]`)
	err := machine.Run(failingReader{failure}, io.Discard)
	if !errors.Is(err, failure) {
		t.Fatalf("expected input error, got %v", err)
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func newMachine(t *testing.T, program string) *StackMachine {
	t.Helper()
	machine, err := NewStackMachine([]byte(program))
	if err != nil {
		t.Fatal(err)
	}
	return machine
}

func uncheckedMachine(t *testing.T, program string) *StackMachine {
	t.Helper()
	machine, err := parseProgram([]byte(program))
	if err != nil {
		t.Fatal(err)
	}
	return machine
}
