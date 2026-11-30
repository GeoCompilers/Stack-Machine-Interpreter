package stackmachine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestAggregateInstructions(t *testing.T) {
	for _, test := range []struct{ name, code, input, output, message string }{
		{"array_order", `[{"BEGIN":[0,0]},{"CONST":1},{"CONST":2},{"CONST":3},{"ARRAY":3},"WRITE","END"]`, "", "[1, 2, 3]", ""},
		{"array_preserves_lower_stack", `[{"BEGIN":[0,0]},{"CONST":99},{"CONST":1},{"CONST":2},{"ARRAY":2},"WRITE","WRITE","END"]`, "", "[1, 2], 99", ""},
		{"empty_array", `[{"BEGIN":[0,0]},{"ARRAY":0},"WRITE","END"]`, "", "[]", ""},
		{"empty_array_preserves_stack", `[{"BEGIN":[0,0]},{"CONST":7},{"ARRAY":0},"WRITE","WRITE","END"]`, "", "[], 7", ""},
		{"stack_backing_storage", `[{"BEGIN":[0,0]},{"CONST":1},{"CONST":2},{"ARRAY":2},{"ST":{"Glob":"a"}},{"CONST":99},{"CONST":100},{"ARRAY":2},"WRITE",{"LD":{"Glob":"a"}},"WRITE","END"]`, "", "[99, 100], [1, 2]", ""},
		{"nested_mixed", `[{"BEGIN":[0,0]},{"CONST":1},{"STRING":"x"},{"CONST":2},{"ARRAY":1},{"ARRAY":3},"WRITE","END"]`, "", "[1, \"x\", [2]]", ""},
		{"string_empty", `[{"BEGIN":[0,0]},{"STRING":""},"WRITE",{"CONST":1},"WRITE","END"]`, "", "\"\", 1", ""},
		{"string_literal_quotes", `[{"BEGIN":[0,0]},{"STRING":"\"abc\""},"WRITE","END"]`, "", "\"\"abc\"\"", ""},
		{"string_byte_length", `[{"BEGIN":[0,0]},{"STRING":"я🙂"},"LENGTH","WRITE","END"]`, "", "6", ""},
		{"string_byte_element", `[{"BEGIN":[0,0]},{"STRING":"я"},{"CONST":1},"ELEM","WRITE","END"]`, "", "143", ""},
		{"array_element", `[{"BEGIN":[0,0]},{"STRING":"x"},{"CONST":2},{"ARRAY":2},{"CONST":0},"ELEM","WRITE","END"]`, "", "\"x\"", ""},
		{"set_alias_and_deferred_write", `[{"BEGIN":[0,0]},{"STRING":"abc"},{"ST":{"Glob":"a"}},{"LD":{"Glob":"a"}},{"ST":{"Glob":"b"}},{"LD":{"Glob":"a"}},"WRITE",{"LD":{"Glob":"b"}},{"CONST":1},{"CONST":90},"SET","END"]`, "", "\"aZc\"", ""},
		{"independent_string_literals", `[{"BEGIN":[0,0]},{"STRING":"abc"},{"ST":{"Glob":"a"}},{"LD":{"Glob":"a"}},"WRITE",{"LD":{"Glob":"a"}},{"CONST":0},{"CONST":90},"SET",{"STRING":"abc"},"WRITE","END"]`, "", "\"Zbc\", \"abc\"", ""},
		{"array_set_changes_type", `[{"BEGIN":[0,0]},{"CONST":1},{"ARRAY":1},{"ST":{"Glob":"a"}},{"LD":{"Glob":"a"}},"WRITE",{"LD":{"Glob":"a"}},{"CONST":0},{"STRING":"x"},"SET","END"]`, "", "[\"x\"]", ""},
		{"set_leaves_no_result", `[{"BEGIN":[0,0]},{"CONST":8},{"STRING":"a"},{"CONST":0},{"CONST":90},"SET","WRITE","END"]`, "", "8", ""},
		{"read_mixed", `[{"BEGIN":[0,0]},"READ","WRITE","READ","WRITE","END"]`, `"hello",[1,"x",[]]`, "\"hello\", [1, \"x\", []]", ""},
		{"read_quote", `[{"BEGIN":[0,0]},"READ","WRITE","END"]`, `"a""b"`, "\"a\"b\"", ""},
		{"read_comments", `[{"BEGIN":[0,0]},"READ","WRITE","END"]`, `(* nested (* comment *) *) [1,-- x
"a",[]]`, "[1, \"a\", []]", ""},
		{"bad_input_before_execution", `[{"BEGIN":[0,0]},{"CONST":7},"WRITE","END"]`, "1,", "", "Input error:"},
		{"bounds", `[{"BEGIN":[0,0]},{"STRING":"ab"},{"CONST":2},"ELEM","DROP","END"]`, "", "", "ERROR: index 2 is out of bounds [0, 2)"},
		{"negative_index", `[{"BEGIN":[0,0]},{"ARRAY":0},{"CONST":-1},"ELEM","DROP","END"]`, "", "", "ERROR: index -1 is out of bounds [0, 0)"},
		{"index_type_first", `[{"BEGIN":[0,0]},{"CONST":1},{"STRING":"x"},"ELEM","DROP","END"]`, "", "", `ERROR: integer value expected but ""x"" given`},
		{"object_type", `[{"BEGIN":[0,0]},{"CONST":1},{"CONST":0},"ELEM","DROP","END"]`, "", "", `ERROR: array/string value expected but "1" is given`},
		{"length_type", `[{"BEGIN":[0,0]},{"CONST":1},"LENGTH","DROP","END"]`, "", "", `ERROR: array/string/sexp value expected but "1" given`},
		{"set_bounds_before_value_type", `[{"BEGIN":[0,0]},{"STRING":"a"},{"CONST":1},{"ARRAY":0},"SET","END"]`, "", "", "ERROR: index 1 is out of bounds [0, 1)"},
		{"char_overflow", `[{"BEGIN":[0,0]},{"STRING":"a"},{"CONST":0},{"CONST":256},"SET","END"]`, "", "", "ERROR: Char.chr"},
		{"char_negative", `[{"BEGIN":[0,0]},{"STRING":"a"},{"CONST":0},{"CONST":-1},"SET","END"]`, "", "", "ERROR: Char.chr"},
		{"char_zero", `[{"BEGIN":[0,0]},{"STRING":"a"},{"ST":{"Glob":"s"}},{"LD":{"Glob":"s"}},{"CONST":0},{"CONST":0},"SET",{"LD":{"Glob":"s"}},"WRITE","END"]`, "", "\"\u0000\"", ""},
		{"char_255", `[{"BEGIN":[0,0]},{"STRING":"a"},{"ST":{"Glob":"s"}},{"LD":{"Glob":"s"}},{"CONST":0},{"CONST":255},"SET",{"LD":{"Glob":"s"}},"WRITE","END"]`, "", "\"�\"", ""},
		{"truncated_utf8", `[{"BEGIN":[0,0]},{"STRING":"ab"},{"ST":{"Glob":"s"}},{"LD":{"Glob":"s"}},{"CONST":0},{"CONST":226},"SET",{"LD":{"Glob":"s"}},{"CONST":1},{"CONST":130},"SET",{"LD":{"Glob":"s"}},"WRITE","END"]`, "", "\"��\"", ""},
		{"condition_type", `[{"BEGIN":[0,0]},{"STRING":"a"},{"JZ":"end"},{"LABEL":"end"},"END"]`, "", "", `ERROR: integer value expected but ""a"" given`},
		{"right_operand_type_first", `[{"BEGIN":[0,0]},{"STRING":"left"},{"STRING":"right"},{"BINOP":"-"},"DROP","END"]`, "", "", `ERROR: integer value expected but ""right"" given`},
		{"partial_output_discarded", `[{"BEGIN":[0,0]},{"CONST":7},"WRITE",{"LD":{"Glob":"missing"}},"WRITE","END"]`, "", "", `ERROR: variable "missing" is undefined`},
	} {
		t.Run(test.name, func(t *testing.T) {
			machine := newMachine(t, test.code)
			for i := 0; i < 2; i++ {
				var out bytes.Buffer
				err := machine.Run(strings.NewReader(test.input), &out)
				if test.message == "" && err != nil || test.message != "" && (err == nil || !strings.HasPrefix(err.Error(), test.message)) {
					t.Fatalf("err=%v, want %q", err, test.message)
				}
				if out.String() != test.output {
					t.Fatalf("output=%q, want %q", out.String(), test.output)
				}
			}
		})
	}
}

func TestAggregateUnderflow(t *testing.T) {
	for opcode, count := range map[string]int{"LENGTH": 1, "ELEM": 2, "SET": 3, "ARRAY": 4} {
		for available := 0; available < count; available++ {
			t.Run(fmt.Sprintf("%s_%d", opcode, available), func(t *testing.T) {
				instructions := make([]any, 0, available+1)
				for i := 0; i < available; i++ {
					instructions = append(instructions, map[string]int32{"CONST": int32(i)})
				}
				if opcode == "ARRAY" {
					instructions = append(instructions, map[string]int32{"ARRAY": int32(count)})
				} else {
					instructions = append(instructions, opcode)
				}
				instructions = append(instructions, "END")
				code, _ := json.Marshal(instructions)
				machine := uncheckedMachine(t, string(code))
				var out bytes.Buffer
				err := machine.Run(strings.NewReader(""), &out)
				if err != errStack || out.Len() != 0 {
					t.Fatalf("err=%v, output=%q", err, out.String())
				}
			})
		}
	}
	machine := uncheckedMachine(t, `[{"BEGIN":[0,0]},{"ARRAY":2147483647},"END"]`)
	if err := machine.Run(strings.NewReader(""), &bytes.Buffer{}); err != errStack {
		t.Fatalf("large count: %v", err)
	}
}

func TestInvalidAggregateInstructions(t *testing.T) {
	for _, code := range []string{
		`[{"BEGIN":[0,0]},{"ARRAY":-1},"END"]`, `[{"BEGIN":[0,0]},{"ARRAY":null},"END"]`, `[{"BEGIN":[0,0]},{"ARRAY":1.5},"END"]`, `[{"BEGIN":[0,0]},{"ARRAY":2147483648},"END"]`, `[{"BEGIN":[0,0]},{"ARRAY":"1"},"END"]`,
		`[{"BEGIN":[0,0]},{"ARRAY":1,"ARRAY":2},"END"]`, `[{"BEGIN":[0,0]},"ARRAY","END"]`, `[{"BEGIN":[0,0]},"STRING","END"]`, `[{"BEGIN":[0,0]},{"STRING":null},"END"]`, `[{"BEGIN":[0,0]},{"STRING":1},"END"]`,
		`[{"BEGIN":[0,0]},{"STRING":[]},"END"]`, `[{"BEGIN":[0,0]},{"STRING":"x","STRING":"y"},"END"]`, `[{"BEGIN":[0,0]},{"LENGTH":0},"END"]`, `[{"BEGIN":[0,0]},{"ELEM":null},"END"]`, `[{"BEGIN":[0,0]},{"SET":[]},"END"]`,
	} {
		if _, err := NewStackMachine([]byte(code)); err == nil {
			t.Fatalf("accepted invalid instruction: %s", code)
		}
	}
}
