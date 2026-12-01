package gads

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// UserError is a validation failure reported back to the model as
// {"error":true,"message":...}.
type UserError string

func (e UserError) Error() string { return string(e) }

func errorf(format string, a ...any) error { return UserError(fmt.Sprintf(format, a...)) }

// ErrorText renders any error as the tool error payload.
func ErrorText(err error) string {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return badRequest(apiErr.Detail)
	}
	return badRequest(err.Error())
}

func badRequest(message string) string {
	raw, _ := json.Marshal(map[string]any{"error": true, "message": message})
	return string(raw)
}

// Args is the raw tool argument object.
type Args map[string]any

// Has reports whether key is present and not null.
func (a Args) Has(key string) bool { return a[key] != nil }

// Str returns the argument as a string ("" when absent).
func (a Args) Str(key string) string {
	if !a.Has(key) {
		return ""
	}
	return stringify(a[key])
}

// StrOr returns the argument or def when absent.
func (a Args) StrOr(key, def string) string {
	if !a.Has(key) {
		return def
	}
	return stringify(a[key])
}

// True reports whether the argument is the boolean true.
func (a Args) True(key string) bool {
	b, ok := a[key].(bool)
	return ok && b
}

// Num returns the argument as a number, def when absent, NaN when unparsable.
func (a Args) Num(key string, def float64) float64 {
	if !a.Has(key) {
		return def
	}
	return toNumber(a[key])
}

func toNumber(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, err := n.Float64()
		if err != nil {
			return math.NaN()
		}
		return f
	case bool:
		if n {
			return 1
		}
		return 0
	case string:
		s := strings.TrimSpace(n)
		if s == "" {
			return 0
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return math.NaN()
		}
		return f
	}
	return math.NaN()
}

func stringify(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case float64:
		return formatNumber(val)
	case int:
		return strconv.Itoa(val)
	case bool:
		return strconv.FormatBool(val)
	case nil:
		return ""
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}

func formatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func validateIntRange(name string, value, minimum, maximum float64) error {
	if math.IsNaN(value) || value != math.Trunc(value) || value < minimum || value > maximum {
		return errorf("%s must be an integer between %s and %s.", name, formatNumber(minimum), formatNumber(maximum))
	}
	return nil
}

func validateOption(name, value string, allowed ...string) error {
	for _, item := range allowed {
		if item == value {
			return nil
		}
	}
	sorted := append([]string(nil), allowed...)
	sort.Strings(sorted)
	return errorf("Invalid %s: %s. Allowed values: %s.", name, value, strings.Join(sorted, ", "))
}

var idRE = regexp.MustCompile(`^\d{1,20}$`)

// idArg validates an optional numeric entity id (campaign_id, ad_group_id...).
// It returns "" when the argument is absent.
func idArg(a Args, name string) (string, error) {
	if !a.Has(name) {
		return "", nil
	}
	id := strings.TrimSpace(a.Str(name))
	if !idRE.MatchString(id) {
		return "", errorf("%s must be a numeric id.", name)
	}
	return id, nil
}

// toMicros converts currency units to whole micros.
func toMicros(v float64) int64 { return int64(math.Floor(v*1_000_000 + 0.5)) }

// budgetGuard rejects non-positive amounts and amounts above the ceiling
// (both in account currency units) unless confirmed.
func budgetGuard(amount, ceiling float64, confirm bool) error {
	if math.IsNaN(amount) || toMicros(amount) < 1 {
		return UserError("amount must be greater than 0.")
	}
	if amount > ceiling && !confirm {
		return errorf("amount is %s, above the configured ceiling of %s (account currency units). Pass confirm_budget=true to confirm this budget.",
			formatNumber(amount), formatNumber(ceiling))
	}
	return nil
}
