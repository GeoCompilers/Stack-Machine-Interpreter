package runtime

func TestType(value Value, kind string) bool {
	switch kind {
	case "int":
		_, ok := value.(int32)
		return ok
	case "string":
		_, ok := value.([]byte)
		return ok
	case "array":
		_, ok := value.(*array)
		return ok
	case "sexp":
		_, ok := value.(*sexpression)
		return ok
	}
	return false
}

func TestTag(value Value, name string, length int32) bool {
	s, ok := value.(*sexpression)
	return ok && s.name == name && int64(len(s.args)) == int64(length)
}
