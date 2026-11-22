package runtime

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type Value = any

// Function lets the runtime format a function without depending on its AST.
type Function interface{ Parameters() []string }

type operandTypeError struct{ operator, left, right string }

func (e *operandTypeError) Error() string {
	return fmt.Sprintf(`ERROR: binary operator "%s" is applied to %s and %s`, e.operator, e.left, e.right)
}

type array struct{ elements []Value }
type sexpression struct {
	name string
	args []Value
}

var errCycle = errors.New("ERROR: cyclic array")
var errSExpressionCycle = errors.New("ERROR: cyclic S-expression")

func format(v Value, active map[Value]bool) (string, error) {
	switch v := v.(type) {
	case int32:
		return strconv.FormatInt(int64(v), 10), nil
	case []byte:
		return `"` + string(v) + `"`, nil
	case Function:
		return "fun (" + strings.Join(v.Parameters(), ", ") + ")", nil
	case *sexpression:
		if active[v] {
			return "", errSExpressionCycle
		}
		active[v] = true
		defer delete(active, v)
		if text, proper, err := formatList(v, active); proper || err != nil {
			return text, err
		}
		if len(v.args) == 0 {
			return v.name, nil
		}
		args := make([]string, len(v.args))
		for i, arg := range v.args {
			var err error
			args[i], err = format(arg, active)
			if err != nil {
				return "", err
			}
		}
		return v.name + " (" + strings.Join(args, ", ") + ")", nil
	case *array:
		if active[v] {
			return "", errCycle
		}
		active[v] = true
		defer delete(active, v)
		elements := make([]string, len(v.elements))
		for i, e := range v.elements {
			var err error
			elements[i], err = format(e, active)
			if err != nil {
				return "", err
			}
		}
		return "[" + strings.Join(elements, ", ") + "]", nil
	default:
		return "", fmt.Errorf("runtime: unsupported value %T", v)
	}
}

// Walk list tails iteratively. Only ancestors are active, so shared tails and
// repeated subexpressions remain legal while actual cycles are rejected.
func formatList(v *sexpression, active map[Value]bool) (string, bool, error) {
	var parts []string
	var tails []*sexpression
	defer func() {
		for _, tail := range tails {
			delete(active, tail)
		}
	}()
	for {
		if v.name == "nil" && len(v.args) == 0 {
			return "{" + strings.Join(parts, ", ") + "}", true, nil
		}
		if v.name != "cons" || len(v.args) != 2 {
			return "", false, nil
		}
		head, err := format(v.args[0], active)
		if err != nil {
			return "", false, err
		}
		parts = append(parts, head)
		tail, ok := v.args[1].(*sexpression)
		if !ok {
			return "", false, nil
		}
		if active[tail] {
			return "", false, errSExpressionCycle
		}
		active[tail] = true
		tails = append(tails, tail)
		v = tail
	}
}

func Format(v Value) (string, error) {
	return format(v, make(map[Value]bool))
}
func Integer(v Value) (int32, error) {
	if n, ok := v.(int32); ok {
		return n, nil
	}
	text, err := Format(v)
	if err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("ERROR: integer value expected but \"%s\" given", text)
}

func Length(v Value) (int32, error) {
	switch v := v.(type) {
	case []byte:
		return int32(len(v)), nil
	case *array:
		return int32(len(v.elements)), nil
	case *sexpression:
		return int32(len(v.args)), nil
	default:
		text, err := Format(v)
		if err != nil {
			return 0, err
		}
		return 0, fmt.Errorf(`ERROR: array/string/sexp value expected but "%s" given`, text)
	}
}

func checkIndex(v Value, index int32) error {
	n, err := Length(v)
	if err != nil {
		text, formatErr := Format(v)
		if formatErr != nil {
			return formatErr
		}
		return fmt.Errorf(`ERROR: array/string value expected but "%s" is given`, text)
	}
	if index < 0 || index >= n {
		return fmt.Errorf("ERROR: index %d is out of bounds [0, %d)", index, n)
	}
	return nil
}

type valuePair struct{ left, right Value }

func compare(op string, left, right Value, active map[valuePair]bool) (int, error) {
	switch l := left.(type) {
	case int32:
		if r, ok := right.(int32); ok {
			if l < r {
				return -1, nil
			}
			if l > r {
				return 1, nil
			}
			return 0, nil
		}
	case []byte:
		if r, ok := right.([]byte); ok {
			return bytes.Compare(l, r), nil
		}
	case *sexpression:
		if r, ok := right.(*sexpression); ok {
			if c := strings.Compare(l.name, r.name); c != 0 {
				return c, nil
			}
			if len(l.args) < len(r.args) {
				return -1, nil
			}
			if len(l.args) > len(r.args) {
				return 1, nil
			}
			pair := valuePair{l, r}
			if active[pair] {
				return 0, errSExpressionCycle
			}
			active[pair] = true
			defer delete(active, pair)
			for i := range l.args {
				c, err := compare(op, l.args[i], r.args[i], active)
				if err != nil || c != 0 {
					return c, err
				}
			}
			return 0, nil
		}
	case *array:
		if r, ok := right.(*array); ok {
			if len(l.elements) < len(r.elements) {
				return -1, nil
			}
			if len(l.elements) > len(r.elements) {
				return 1, nil
			}
			pair := valuePair{l, r}
			if active[pair] {
				return 0, errCycle
			}
			active[pair] = true
			defer delete(active, pair)
			for i := range l.elements {
				c, err := compare(op, l.elements[i], r.elements[i], active)
				if err != nil || c != 0 {
					return c, err
				}
			}
			return 0, nil
		}
	}
	return 0, binaryTypeError(op, left, right)
}

func ValidOperator(op string) bool {
	switch op {
	case "+", "-", "*", "/", "%", "==", "!=", "<", "<=", ">", ">=", "&&", "!!":
		return true
	}
	return false
}
func Binary(op string, left, right Value) (Value, error) {
	if op == "+" {
		return add(left, right)
	}
	switch op {
	case "==", "!=", "<", "<=", ">", ">=":
		diagnosticOp := op
		if op == "==" {
			diagnosticOp = "="
		}
		if op == "!=" {
			diagnosticOp = "<>"
		}
		c, err := compare(diagnosticOp, left, right, make(map[valuePair]bool))
		if err != nil {
			var mismatch *operandTypeError
			if op == "==" && errors.As(err, &mismatch) {
				return int32(0), nil
			}
			return nil, err
		}
		result := false
		switch op {
		case "==":
			result = c == 0
		case "!=":
			result = c != 0
		case "<":
			result = c < 0
		case "<=":
			result = c <= 0
		case ">":
			result = c > 0
		case ">=":
			result = c >= 0
		}
		if result {
			return int32(1), nil
		}
		return int32(0), nil
	}
	r, err := Integer(right)
	if err != nil {
		return nil, err
	}
	l, err := Integer(left)
	if err != nil {
		return nil, err
	}
	switch op {
	case "-":
		return l - r, nil
	case "*":
		return l * r, nil
	case "/", "%":
		if r == 0 {
			return nil, errors.New("Division_by_zero")
		}
		if op == "/" {
			return l / r, nil
		}
		return l % r, nil
	case "&&":
		if l != 0 && r != 0 {
			return int32(1), nil
		}
		return int32(0), nil
	case "!!":
		if l != 0 || r != 0 {
			return int32(1), nil
		}
		return int32(0), nil
	}
	return nil, fmt.Errorf("unknown operator %q", op)
}

func add(left, right Value) (Value, error) {
	var l, r []byte
	switch left := left.(type) {
	case int32:
		if right, ok := right.(int32); ok {
			return left + right, nil
		}
		l = strconv.AppendInt(nil, int64(left), 10)
	case []byte:
		l = left
	default:
		return nil, binaryTypeError("+", left, right)
	}
	switch right := right.(type) {
	case int32:
		r = strconv.AppendInt(nil, int64(right), 10)
	case []byte:
		r = right
	default:
		return nil, binaryTypeError("+", left, right)
	}
	result := make([]byte, 0, len(l)+len(r))
	result = append(result, l...)
	return append(result, r...), nil
}

func binaryTypeError(op string, left, right Value) error {
	l, err := Format(left)
	if err != nil {
		return err
	}
	r, err := Format(right)
	if err != nil {
		return err
	}
	return &operandTypeError{operator: op, left: l, right: r}
}

func decodeText(text string) string {
	// The reference replaces each invalid UTF-8 byte separately.
	var out strings.Builder
	for _, r := range text {
		out.WriteRune(r)
	}
	return out.String()
}

func NewString(text string) Value { return []byte(text) }

func NewArray(elements []Value) Value {
	return &array{elements: append([]Value(nil), elements...)}
}

func NewSExpression(name string, args []Value) Value {
	return &sexpression{name: name, args: append([]Value(nil), args...)}
}

func Element(object, index Value) (Value, error) {
	i, err := Integer(index)
	if err != nil {
		return nil, err
	}
	if err := checkIndex(object, i); err != nil {
		return nil, err
	}
	switch object := object.(type) {
	case []byte:
		return int32(object[i]), nil
	case *array:
		return object.elements[i], nil
	case *sexpression:
		return object.args[i], nil
	default:
		return nil, fmt.Errorf("unsupported value %T", object)
	}
}

func Set(object, index, v Value) error {
	i, err := Integer(index)
	if err != nil {
		return err
	}
	if err := checkIndex(object, i); err != nil {
		return err
	}
	switch object := object.(type) {
	case *array:
		object.elements[i] = v
	case *sexpression:
		object.args[i] = v
	case []byte:
		n, err := Integer(v)
		if err != nil {
			return err
		}
		if n < 0 || n > 255 {
			return errors.New("ERROR: Char.chr")
		}
		object[i] = byte(n)
	default:
		return fmt.Errorf("unsupported value %T", object)
	}
	return nil
}

func NormalizeError(err error) error {
	text := decodeText(err.Error())
	if text == err.Error() {
		return err
	}
	return errors.New(text)
}

func WriteOutput(output io.Writer, values []Value) error {
	results := make([]string, len(values))
	for i, v := range values {
		var err error
		results[i], err = Format(v)
		if err != nil {
			return err
		}
	}
	text := decodeText(strings.Join(results, ", "))
	if text == "" {
		return nil
	}
	n, err := io.WriteString(output, text)
	if err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	if n != len(text) {
		return fmt.Errorf("write output: %w", io.ErrShortWrite)
	}
	return nil
}
