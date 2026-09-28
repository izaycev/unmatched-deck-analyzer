package recon

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Describe строит «карту» JSON: пути полей, их типы и пример значения.
// Элементы массивов объединяются под путём с суффиксом [].
func Describe(data []byte) ([]Field, string, error) {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, "", err
	}
	acc := map[string]*fieldAcc{}
	walk(v, "", acc, 0)
	out := make([]Field, 0, len(acc))
	for p, a := range acc {
		types := make([]string, 0, len(a.types))
		for t := range a.types {
			types = append(types, t)
		}
		sort.Strings(types)
		out = append(out, Field{Path: p, Types: types, Example: a.example})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, topLevel(v), nil
}

type fieldAcc struct {
	types   map[string]bool
	example string
}

const maxDepth = 10

func walk(v any, path string, acc map[string]*fieldAcc, depth int) {
	if depth > maxDepth {
		return
	}
	if path != "" {
		a := acc[path]
		if a == nil {
			a = &fieldAcc{types: map[string]bool{}}
			acc[path] = a
		}
		a.types[typeName(v)] = true
		if a.example == "" {
			a.example = example(v)
		}
	}
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			walk(child, join(path, k), acc, depth+1)
		}
	case []any:
		for _, child := range t {
			walk(child, path+"[]", acc, depth+1)
		}
	}
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func typeName(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case float64:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return fmt.Sprintf("%T", v)
}

func example(v any) string {
	switch t := v.(type) {
	case string:
		s := strings.ReplaceAll(t, "\n", " ")
		if r := []rune(s); len(r) > 60 {
			s = string(r[:60]) + "…"
		}
		return fmt.Sprintf("%q", s)
	case float64, bool:
		return fmt.Sprint(t)
	case []any:
		return fmt.Sprintf("[%d эл.]", len(t))
	case map[string]any:
		return fmt.Sprintf("{%d полей}", len(t))
	}
	return ""
}

func topLevel(v any) string {
	switch t := v.(type) {
	case []any:
		return fmt.Sprintf("массив из %d элементов", len(t))
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return "объект: " + strings.Join(keys, ", ")
	}
	return typeName(v)
}
