package gads

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const responseCharBudget = 60_000

// compact removes null values recursively.
func compact(v any) any {
	switch val := v.(type) {
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = compact(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			if item != nil {
				out[k] = compact(item)
			}
		}
		return out
	}
	return v
}

func serialise(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(compact(v)); err != nil {
		return badRequest("Could not encode response: " + err.Error())
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

func ok(v any) string { return serialise(v) }

// okTrimmed trims large responses to the context budget and adds a note.
func okTrimmed(v map[string]any) string {
	data, note := enforceBudget(v)
	if note != "" {
		out := make(map[string]any, len(data)+1)
		for k, item := range data {
			out[k] = item
		}
		out["_response"] = map[string]any{"note": note}
		data = out
	}
	return ok(data)
}

type listField struct {
	container map[string]any
	key       string
	list      []any
}

func collectListFields(v any, out *[]listField) {
	switch val := v.(type) {
	case []any:
		for _, item := range val {
			collectListFields(item, out)
		}
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			switch item := val[k].(type) {
			case []any:
				*out = append(*out, listField{val, k, item})
				collectListFields(item, out)
			case map[string]any:
				collectListFields(item, out)
			}
		}
	}
}

func enforceBudget(data map[string]any) (map[string]any, string) {
	if len(serialise(data)) <= responseCharBudget {
		return data, ""
	}
	working := deepCopy(data).(map[string]any)
	dropped := map[string]int{}
	var order []string
	for i := 0; i < 80; i++ {
		var fields []listField
		collectListFields(working, &fields)
		if len(fields) == 0 {
			break
		}
		best := fields[0]
		bestSize := len(serialise(best.list))
		for _, f := range fields[1:] {
			if size := len(serialise(f.list)); size > bestSize {
				best, bestSize = f, size
			}
		}
		if len(best.list) <= 1 {
			break
		}
		keep := max(1, len(best.list)/2)
		if _, seen := dropped[best.key]; !seen {
			order = append(order, best.key)
		}
		dropped[best.key] += len(best.list) - keep
		best.container[best.key] = best.list[:keep]
		if len(serialise(working)) <= responseCharBudget {
			break
		}
	}
	if len(dropped) == 0 {
		return working, ""
	}
	parts := make([]string, len(order))
	for i, key := range order {
		parts[i] = fmt.Sprintf("%d from '%s'", dropped[key], key)
	}
	return working, "Trimmed to fit the context budget: dropped " + strings.Join(parts, ", ") + ". Narrow the query, add LIMIT or lower max_rows/limit."
}

func deepCopy(v any) any {
	switch val := v.(type) {
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = deepCopy(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = deepCopy(item)
		}
		return out
	}
	return v
}
