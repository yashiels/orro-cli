package tuya

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func shapeOf(raw []byte) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return fmt.Sprintf("unparseable(%d bytes)", len(raw))
	}
	return shapeValue(v, 0)
}

func shapeValue(v any, depth int) string {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			if depth < 3 {
				parts = append(parts, k+":"+shapeValue(t[k], depth+1))
			} else {
				parts = append(parts, k)
			}
		}
		return "{" + strings.Join(parts, ",") + "}"
	case []any:
		return fmt.Sprintf("[%d]", len(t))
	case string:
		return fmt.Sprintf("str(%d)", len(t))
	case bool:
		return fmt.Sprint(t)
	case nil:
		return "null"
	default:
		return "num"
	}
}
