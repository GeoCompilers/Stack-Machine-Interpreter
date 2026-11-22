package runtime

import (
	"bytes"
	"testing"
)

type testFunction struct{}

func (testFunction) Parameters() []string { return []string{"x", "y"} }

func TestValueFormatting(t *testing.T) {
	values := []Value{NewString("x"), NewArray([]Value{int32(1), NewString("y")})}
	var out bytes.Buffer
	if err := WriteOutput(&out, values); err != nil || out.String() != `"x", [1, "y"]` {
		t.Fatalf("out=%q error=%v", out.String(), err)
	}
	if v, err := Binary("==", int32(1), NewString("x")); err != nil || v != int32(0) {
		t.Fatalf("v=%v err=%v", v, err)
	}
	if text, err := Format(NewArray([]Value{testFunction{}})); err != nil || text != "[fun (x, y)]" {
		t.Fatalf("text=%q err=%v", text, err)
	}
}

func TestFunctionEqualityAndCycles(t *testing.T) {
	if v, err := Binary("==", testFunction{}, testFunction{}); err != nil || v != int32(0) {
		t.Fatalf("v=%v err=%v", v, err)
	}
	if _, err := Binary("!=", testFunction{}, testFunction{}); err == nil {
		t.Fatal("inequality should reject functions")
	}
	array := NewArray([]Value{int32(0)})
	if err := Set(array, int32(0), array); err != nil {
		t.Fatal(err)
	}
	if _, err := Binary("==", array, array); err != errCycle {
		t.Fatalf("cycle hidden by equality: %v", err)
	}
}
