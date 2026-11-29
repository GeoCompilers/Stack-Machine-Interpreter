package compiler

import (
	"encoding/json"
	"fmt"

	"stack-machine-interpreter/internal/stackmachine"
)

func Compile(programJSON []byte) ([]byte, error) {
	program, err := decodeStatement(programJSON)
	if err != nil {
		return nil, err
	}
	generator := generator{instructions: make([]any, 0), names: make(map[string]binding), globals: make(map[string]binding), strict: hasScopes(program)}
	generator.emit("BEGIN")
	endLabel := generator.label("end")
	var used bool
	if scope, ok := program.(scopeStatement); ok {
		used, err = generator.compileScope(scope, endLabel, true)
	} else {
		used, err = generator.compileStatement(program, endLabel)
	}
	if err != nil {
		return nil, err
	}
	if used {
		generator.emitString("LABEL", endLabel)
	}
	generator.emit("END")
	generator.instructions[0] = map[string]any{"BEGIN": []int{0, generator.maxLocals}}
	if !generator.strict && generator.maxLocals == 0 && len(generator.functions) == 0 {
		generator.instructions = generator.instructions[1 : len(generator.instructions)-1]
	}
	for i := 0; i < len(generator.functions); i++ {
		if err := generator.compileFunction(generator.functions[i]); err != nil {
			return nil, err
		}
	}
	result, err := json.MarshalIndent(generator.instructions, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode program: %w", err)
	}
	return append(result, '\n'), nil
}

func CompileListing(programJSON []byte) ([]byte, error) {
	code, err := Compile(programJSON)
	if err != nil {
		return nil, err
	}
	return stackmachine.Listing(code)
}
