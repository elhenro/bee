package frontmatter

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// Unmarshal decodes the frontmatter YAML subset into out (a pointer to a struct,
// slice, map, or scalar).
func Unmarshal(data []byte, out any) error {
	root, err := parse(data)
	if err != nil {
		return err
	}
	rv := reflect.ValueOf(out)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("frontmatter: out must be a non-nil pointer")
	}
	return decodeValue(root, rv.Elem())
}

func decodeValue(v any, dst reflect.Value) error {
	if v == nil {
		return nil
	}
	if sc, ok := v.(scalar); ok && sc.plain && isNull(sc.val) {
		return nil
	}
	if dst.Kind() == reflect.Pointer {
		if dst.IsNil() {
			dst.Set(reflect.New(dst.Type().Elem()))
		}
		return decodeValue(v, dst.Elem())
	}
	if dst.Kind() == reflect.Interface {
		if dst.NumMethod() != 0 {
			return fmt.Errorf("frontmatter: cannot decode into non-empty interface %s", dst.Type())
		}
		dst.Set(reflect.ValueOf(toAny(v)))
		return nil
	}
	switch dst.Kind() {
	case reflect.String:
		sc, ok := v.(scalar)
		if !ok {
			return decodeError(v, dst)
		}
		dst.SetString(sc.val)
		return nil
	case reflect.Bool:
		sc, ok := v.(scalar)
		if !ok {
			return decodeError(v, dst)
		}
		b, err := parseBool(sc.val)
		if err != nil {
			return err
		}
		dst.SetBool(b)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		sc, ok := v.(scalar)
		if !ok {
			return decodeError(v, dst)
		}
		n, err := strconv.ParseInt(sc.val, 10, 64)
		if err != nil {
			return fmt.Errorf("frontmatter: invalid integer %q", sc.val)
		}
		dst.SetInt(n)
		return nil
	case reflect.Slice:
		list, ok := v.([]any)
		if !ok {
			return decodeError(v, dst)
		}
		out := reflect.MakeSlice(dst.Type(), len(list), len(list))
		for i, item := range list {
			if err := decodeValue(item, out.Index(i)); err != nil {
				return err
			}
		}
		dst.Set(out)
		return nil
	case reflect.Map:
		m, ok := v.(map[string]any)
		if !ok {
			return decodeError(v, dst)
		}
		if dst.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("frontmatter: map key type %s is not supported", dst.Type().Key())
		}
		if dst.IsNil() {
			dst.Set(reflect.MakeMapWithSize(dst.Type(), len(m)))
		}
		for k, item := range m {
			ev := reflect.New(dst.Type().Elem()).Elem()
			if err := decodeValue(item, ev); err != nil {
				return err
			}
			dst.SetMapIndex(reflect.ValueOf(k), ev)
		}
		return nil
	case reflect.Struct:
		m, ok := v.(map[string]any)
		if !ok {
			return decodeError(v, dst)
		}
		t := dst.Type()
		for i := range t.NumField() {
			field := t.Field(i)
			if !field.IsExported() {
				continue
			}
			tag := field.Tag.Get("yaml")
			if tag == "-" {
				continue
			}
			name, _, _ := strings.Cut(tag, ",")
			if name == "" {
				name = strings.ToLower(field.Name)
			}
			item, ok := m[name]
			if !ok {
				continue
			}
			if err := decodeValue(item, dst.Field(i)); err != nil {
				return err
			}
		}
		return nil
	}
	return decodeError(v, dst)
}

func decodeError(v any, dst reflect.Value) error {
	return fmt.Errorf("frontmatter: cannot decode %T into %s", v, dst.Type())
}

func isNull(s string) bool {
	return strings.EqualFold(s, "null") || s == "~"
}

func parseBool(s string) (bool, error) {
	switch strings.ToLower(s) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("frontmatter: invalid boolean %q", s)
}

// toAny converts the parsed tree into the plain Go values an `any` field sees:
// null becomes nil, booleans/ints are typed, and quoted scalars stay strings.
func toAny(v any) any {
	switch x := v.(type) {
	case scalar:
		if !x.plain {
			return x.val
		}
		if isNull(x.val) {
			return nil
		}
		if b, err := parseBool(x.val); err == nil {
			return b
		}
		if n, err := strconv.Atoi(x.val); err == nil {
			return n
		}
		return x.val
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = toAny(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, item := range x {
			out[k] = toAny(item)
		}
		return out
	default:
		return v
	}
}
