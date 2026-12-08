package model

import (
	"fmt"
	"strings"
)

// String 把来源字段归一为字符串；nil 与空数组都视为空值。
func String(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case []any:
		if len(x) == 0 {
			return ""
		}
		return String(x[0])
	case StringList:
		if len(x) == 0 {
			return ""
		}
		return string(x[0])
	case []string:
		if len(x) == 0 {
			return ""
		}
		return strings.TrimSpace(x[0])
	case bool:
		return fmt.Sprintf("%t", x)
	case float64:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", x), "0"), ".")
	default:
		return fmt.Sprint(v)
	}
}

// List 把来源字段归一为字符串列表。
func List(v any) StringList {
	switch x := v.(type) {
	case nil:
		return StringList{}
	case StringList:
		return append(StringList{}, x...)
	case []string:
		return append(StringList{}, x...)
	case []any:
		out := make(StringList, 0, len(x))
		for _, item := range x {
			if s := String(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if x == "" {
			return StringList{}
		}
		return StringList{x}
	default:
		return StringList{String(x)}
	}
}

// Map 把来源字段归一为对象。
func Map(v any) JSONMap {
	switch x := v.(type) {
	case nil:
		return JSONMap{}
	case JSONMap:
		return x
	case map[string]any:
		return JSONMap(x)
	default:
		return JSONMap{}
	}
}

// Empty 判断一个来源字段是否为空。
func Empty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case StringList:
		return len(x) == 0
	case []string:
		return len(x) == 0
	case JSONMap:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	default:
		return false
	}
}
