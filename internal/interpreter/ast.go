package interpreter

import "stack-machine-interpreter/internal/runtime"

type expression struct {
	kind, text  string
	number      int32
	left, right *expression
	elements    []*expression
	call        *call
}

type statement struct {
	kind, name                      string
	value, index, object, condition *expression
	first, second, otherwise        *statement
	branches                        []switchBranch
	decls                           []declaration
	call                            *call
}

type declaration struct {
	name     string
	function *functionValue
}

type call struct {
	name string
	args []*expression
}

type functionValue struct {
	args []string
	body *statement
}

func (f *functionValue) Parameters() []string { return f.args }

type switchBranch struct {
	pattern *runtime.Pattern
	body    *statement
}
