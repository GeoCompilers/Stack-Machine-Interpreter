package interpreter

import (
	"fmt"
	"stack-machine-interpreter/internal/runtime"
)

func (m *machine) invoke(c *call) (runtime.Value, error) {
	value, err := m.env.lookup(c.name)
	if err != nil {
		return nil, err
	}
	function, ok := value.(*functionValue)
	if !ok {
		text, err := runtime.Format(value)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("ERROR: non-functional value %s is called", text)
	}
	if len(c.args) != len(function.args) {
		return nil, fmt.Errorf(`ERROR: function "%s" is called with %d arguments while expecting %d`, c.name, len(c.args), len(function.args))
	}
	args := make([]runtime.Value, len(c.args))
	for i, expression := range c.args {
		args[i], err = m.eval(expression)
		if err != nil {
			return nil, err
		}
	}
	caller, frame := m.env, m.frame
	m.env = newEnvironment(caller)
	m.frame = m.env
	m.frame.declare("_", int32(0))
	for i, name := range function.args {
		m.env.declare(name, args[i])
	}
	defer func() { m.env, m.frame = caller, frame }()
	if _, err := m.exec(function.body); err != nil {
		return nil, err
	}
	return m.frame.variables["_"], nil
}
