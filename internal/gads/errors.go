package gads

import (
	"fmt"
	"strings"
)

// failureMessages renders the GoogleAdsFailure entries of a google.rpc.Status
// ("details" array) as "category.ENUM: message (field.path)" lines.
func failureMessages(status map[string]any) []string {
	var out []string
	details, _ := status["details"].([]any)
	for _, d := range details {
		detail, _ := d.(map[string]any)
		if typ, _ := detail["@type"].(string); !strings.HasSuffix(typ, "GoogleAdsFailure") {
			continue
		}
		errs, _ := detail["errors"].([]any)
		for _, e := range errs {
			if line := failureLine(e); line != "" {
				out = append(out, line)
			}
		}
	}
	return out
}

func failureLine(e any) string {
	item, _ := e.(map[string]any)
	var line string
	if code, _ := item["errorCode"].(map[string]any); len(code) == 1 {
		for k, v := range code {
			line = fmt.Sprintf("%s.%v", k, v)
		}
	}
	if msg, _ := item["message"].(string); msg != "" {
		line += ": " + msg
	}
	if path := fieldPath(item["location"]); path != "" {
		line += " (" + path + ")"
	}
	return line
}

// fieldPath turns location.fieldPathElements into operations[0].create.name.
func fieldPath(location any) string {
	loc, _ := location.(map[string]any)
	elems, _ := loc["fieldPathElements"].([]any)
	var b strings.Builder
	for _, e := range elems {
		el, _ := e.(map[string]any)
		name, _ := el["fieldName"].(string)
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(name)
		if idx, ok := el["index"]; ok {
			fmt.Fprintf(&b, "[%v]", idx)
		}
	}
	return b.String()
}

// partialFailureSummary lists the per-operation errors of a 200 response that
// carries partialFailureError.
func partialFailureSummary(out map[string]any) []string {
	status, _ := out["partialFailureError"].(map[string]any)
	if status == nil {
		return nil
	}
	if lines := failureMessages(status); len(lines) > 0 {
		return lines
	}
	msg, _ := status["message"].(string)
	return []string{msg}
}

// withPartialFailure adds partial_failure_summary to a result when some
// operations failed, so the model cannot miss it.
func withPartialFailure(out map[string]any) map[string]any {
	if lines := partialFailureSummary(out); lines != nil {
		out["partial_failure_summary"] = lines
	}
	return out
}

// hasCode reports whether a failure carries the given error code value.
func hasCode(status map[string]any, value string) bool {
	for _, line := range failureMessages(status) {
		if strings.Contains(line, "."+value) {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}
