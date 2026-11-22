package interpreter

import (
	"fmt"
	"stack-machine-interpreter/internal/runtime"
)

type environment struct {
	variables map[string]runtime.Value
	parent    *environment
}

func newEnvironment(parent *environment) *environment {
	return &environment{variables: make(map[string]runtime.Value), parent: parent}
}

// declare always adds a binding to this exact scope, even when a parent has it.
func (e *environment) declare(name string, value runtime.Value) { e.variables[name] = value }

func (e *environment) find(name string) (*environment, error) {
	for scope := e; scope != nil; scope = scope.parent {
		if _, ok := scope.variables[name]; ok {
			return scope, nil
		}
	}
	return nil, fmt.Errorf(`ERROR: variable "%s" is undefined`, name)
}

func (e *environment) lookup(name string) (runtime.Value, error) {
	scope, err := e.find(name)
	if err != nil {
		return nil, err
	}
	return scope.variables[name], nil
}

func (e *environment) assign(name string, value runtime.Value) error {
	scope, err := e.find(name)
	if err != nil {
		return err
	}
	if _, ok := scope.variables[name].(runtime.Function); ok {
		return fmt.Errorf(`ERROR: "%s" does not designate a variable`, name)
	}
	scope.variables[name] = value
	return nil
}
