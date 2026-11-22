package interpreter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"stack-machine-interpreter/internal/runtime"
)

type fields map[string]json.RawMessage

func object(data json.RawMessage) (fields, error) {
	var f fields
	if err := json.Unmarshal(data, &f); err != nil || f == nil {
		return nil, fmt.Errorf("AST: expected an object")
	}
	return f, nil
}

func (f fields) require(keys ...string) error {
	if len(f) != len(keys) {
		return fmt.Errorf("AST: expected fields %v", keys)
	}
	for _, key := range keys {
		if _, ok := f[key]; !ok {
			return fmt.Errorf("AST: missing field %q", key)
		}
	}
	return nil
}

func scalar[T any](data json.RawMessage) (T, error) {
	var v T
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return v, fmt.Errorf("AST: null is not a value")
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return v, fmt.Errorf("AST: invalid scalar: %w", err)
	}
	return v, nil
}

func decodeExpression(data json.RawMessage) (*expression, error) {
	f, err := object(data)
	if err != nil {
		return nil, err
	}
	e := &expression{}
	switch {
	case f["call"] != nil:
		if err = f.require("call"); err == nil {
			e.kind = "call"
			e.call, err = decodeCall(f["call"])
		}
	case f["sexp"] != nil:
		if err = f.require("sexp", "args"); err != nil {
			break
		}
		e.kind = "sexp"
		e.text, err = scalar[string](f["sexp"])
		if err == nil && e.text == "" {
			err = fmt.Errorf("AST: S-expression name must not be empty")
		}
		if err == nil {
			var raw []json.RawMessage
			raw, err = scalar[[]json.RawMessage](f["args"])
			for _, item := range raw {
				if err != nil {
					break
				}
				var element *expression
				element, err = decodeExpression(item)
				e.elements = append(e.elements, element)
			}
		}
	case f["binop"] != nil:
		if err = f.require("binop", "left", "right"); err != nil {
			break
		}
		e.kind = "binop"
		e.text, err = scalar[string](f["binop"])
		if err == nil && !runtime.ValidOperator(e.text) {
			err = fmt.Errorf("AST: unknown operator %q", e.text)
		}
		if err == nil {
			e.left, err = decodeExpression(f["left"])
		}
		if err == nil {
			e.right, err = decodeExpression(f["right"])
		}
	case f["elem"] != nil:
		if err = f.require("elem", "index"); err != nil {
			break
		}
		e.kind = "elem"
		e.left, err = decodeExpression(f["elem"])
		if err == nil {
			e.right, err = decodeExpression(f["index"])
		}
	default:
		if len(f) != 1 {
			return nil, fmt.Errorf("AST: expected one expression kind")
		}
		for kind, payload := range f {
			e.kind = kind
			switch kind {
			case "const":
				e.number, err = scalar[int32](payload)
			case "var":
				e.text, err = decodeName(payload)
			case "string":
				e.text, err = scalar[string](payload)
			case "length":
				e.left, err = decodeExpression(payload)
			case "array":
				var raw []json.RawMessage
				raw, err = scalar[[]json.RawMessage](payload)
				for _, item := range raw {
					if err != nil {
						break
					}
					var element *expression
					element, err = decodeExpression(item)
					e.elements = append(e.elements, element)
				}
			default:
				err = fmt.Errorf("AST: unknown expression %q", kind)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return e, nil
}

func decodeStatement(data json.RawMessage) (*statement, error) {
	if bytes.Equal(bytes.TrimSpace(data), []byte(`"skip"`)) {
		return &statement{kind: "skip"}, nil
	}
	if v, err := scalar[string](data); err == nil && v == "skip" {
		return &statement{kind: "skip"}, nil
	}
	f, err := object(data)
	if err != nil {
		return nil, err
	}
	if len(f) != 1 {
		return nil, fmt.Errorf("AST: expected one statement kind")
	}
	s := &statement{}
	for kind, payload := range f {
		s.kind = kind
		switch kind {
		case "read":
			s.name, err = decodeName(payload)
		case "scope":
			err = decodeScope(payload, s)
		case "call":
			s.call, err = decodeCall(payload)
		case "return":
			if text, textErr := scalar[string](payload); textErr == nil && text == "" {
				break
			}
			var p fields
			p, err = object(payload)
			if err == nil {
				err = p.require("expr")
			}
			if err == nil {
				s.value, err = decodeExpression(p["expr"])
			}
		case "write":
			s.value, err = decodeExpression(payload)
		case "switch":
			err = decodeSwitch(payload, s)
		case "assn", "set", "seq", "if", "while", "do":
			var p fields
			p, err = object(payload)
			if err != nil {
				break
			}
			switch kind {
			case "assn":
				err = p.require("dst", "src")
				if err == nil {
					s.name, err = decodeName(p["dst"])
				}
				if err == nil {
					s.value, err = decodeExpression(p["src"])
				}
			case "set":
				err = p.require("dst", "idx", "value")
				if err == nil {
					s.object, err = decodeExpression(p["dst"])
				}
				if err == nil {
					s.index, err = decodeExpression(p["idx"])
				}
				if err == nil {
					s.value, err = decodeExpression(p["value"])
				}
			case "seq":
				err = p.require("left", "right")
				if err == nil {
					s.first, err = decodeStatement(p["left"])
				}
				if err == nil {
					s.second, err = decodeStatement(p["right"])
				}
			case "if":
				err = p.require("cond", "then", "else")
				if err == nil {
					s.condition, err = decodeExpression(p["cond"])
				}
				if err == nil {
					s.first, err = decodeStatement(p["then"])
				}
				if err == nil {
					s.otherwise, err = decodeStatement(p["else"])
				}
			case "while", "do":
				err = p.require("cond", "body")
				if err == nil {
					s.condition, err = decodeExpression(p["cond"])
				}
				if err == nil {
					s.first, err = decodeStatement(p["body"])
				}
			}
		default:
			err = fmt.Errorf("AST: unknown statement %q", kind)
		}
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

func decodeSwitch(data json.RawMessage, s *statement) error {
	p, err := object(data)
	if err != nil {
		return err
	}
	if err := p.require("scrutinee", "branches"); err != nil {
		return err
	}
	s.value, err = decodeExpression(p["scrutinee"])
	if err != nil {
		return err
	}
	raw, err := scalar[[]json.RawMessage](p["branches"])
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return fmt.Errorf("AST: switch requires at least one branch")
	}
	for _, data := range raw {
		branch, err := object(data)
		if err != nil {
			return err
		}
		if err := branch.require("pattern", "branch"); err != nil {
			return err
		}
		pattern, err := runtime.DecodePattern(branch["pattern"])
		if err != nil {
			return err
		}
		body, err := decodeStatement(branch["branch"])
		if err != nil {
			return err
		}
		s.branches = append(s.branches, switchBranch{pattern: pattern, body: body})
	}
	return nil
}

func decodeName(data json.RawMessage) (string, error) {
	name, err := scalar[string](data)
	if err == nil && name == "" {
		err = fmt.Errorf("AST: name must not be empty")
	}
	return name, err
}

func decodeCall(data json.RawMessage) (*call, error) {
	p, err := object(data)
	if err != nil {
		return nil, err
	}
	if err := p.require("fun", "args"); err != nil {
		return nil, err
	}
	c := &call{}
	c.name, err = decodeName(p["fun"])
	if err != nil {
		return nil, err
	}
	raw, err := scalar[[]json.RawMessage](p["args"])
	if err != nil {
		return nil, err
	}
	for _, data := range raw {
		arg, err := decodeExpression(data)
		if err != nil {
			return nil, err
		}
		c.args = append(c.args, arg)
	}
	return c, nil
}

func decodeScope(data json.RawMessage, s *statement) error {
	p, err := object(data)
	if err != nil {
		return err
	}
	if err := p.require("decls", "body"); err != nil {
		return err
	}
	raw, err := scalar[[]json.RawMessage](p["decls"])
	if err != nil {
		return err
	}
	for _, data := range raw {
		p, err := object(data)
		if err != nil {
			return err
		}
		if err := p.require("name", "spec"); err != nil {
			return err
		}
		name, err := decodeName(p["name"])
		if err != nil {
			return err
		}
		decl := declaration{name: name}
		if spec, specErr := scalar[string](p["spec"]); specErr != nil || spec != "var" {
			spec, err := object(p["spec"])
			if err != nil {
				return err
			}
			if err := spec.require("fun"); err != nil {
				return err
			}
			function, err := object(spec["fun"])
			if err != nil {
				return err
			}
			if err := function.require("args", "body"); err != nil {
				return err
			}
			args, err := scalar[[]json.RawMessage](function["args"])
			if err != nil {
				return err
			}
			f := &functionValue{}
			for _, arg := range args {
				name, err := decodeName(arg)
				if err != nil {
					return err
				}
				f.args = append(f.args, name)
			}
			f.body, err = decodeStatement(function["body"])
			if err != nil {
				return err
			}
			decl.function = f
		}
		s.decls = append(s.decls, decl)
	}
	s.first, err = decodeStatement(p["body"])
	return err
}
