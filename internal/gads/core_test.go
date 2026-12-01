package gads

import (
	"math"
	"strings"
	"testing"
)

func TestToMicros(t *testing.T) {
	for in, want := range map[float64]int64{1: 1_000_000, 12.5: 12_500_000, 0.1: 100_000, 19.99: 19_990_000, 0.0000004: 0, 0.0000005: 1, 1234.567891: 1_234_567_891} {
		if got := toMicros(in); got != want {
			t.Errorf("toMicros(%v) = %d, want %d", in, got, want)
		}
	}
}

func TestBudgetGuard(t *testing.T) {
	tests := []struct {
		amount, ceiling float64
		confirm         bool
		want            string
	}{
		{50, 100, false, ""},
		{100, 100, false, ""},
		{100.01, 100, false, "amount is 100.01, above the configured ceiling of 100 (account currency units). Pass confirm_budget=true to confirm this budget."},
		{500, 100, true, ""},
		{0, 100, true, "amount must be greater than 0."},
		{-1, 100, true, "amount must be greater than 0."},
		{0.0000001, 100, true, "amount must be greater than 0."},
		{math.NaN(), 100, true, "amount must be greater than 0."},
	}
	for _, tc := range tests {
		err := budgetGuard(tc.amount, tc.ceiling, tc.confirm)
		if (err == nil) != (tc.want == "") || (err != nil && err.Error() != tc.want) {
			t.Errorf("budgetGuard(%v,%v,%v) = %v, want %q", tc.amount, tc.ceiling, tc.confirm, err, tc.want)
		}
	}
}

func TestArgs(t *testing.T) {
	a := Args{"s": "x", "n": 2.5, "i": 3.0, "b": true, "nil": nil, "numstr": " 7 ", "bad": "x1"}
	if a.Str("s") != "x" || a.Str("i") != "3" || a.Str("nil") != "" || a.StrOr("nil", "d") != "d" || !a.True("b") || a.True("s") || a.Has("nil") {
		t.Error("string/bool accessors")
	}
	if a.Num("n", 0) != 2.5 || a.Num("missing", 9) != 9 || a.Num("numstr", 0) != 7 || !math.IsNaN(a.Num("bad", 0)) {
		t.Error("Num")
	}
}

func TestValidators(t *testing.T) {
	if err := validateIntRange("x", 5, 1, 10); err != nil {
		t.Error(err)
	}
	for _, v := range []float64{0, 11, 2.5, math.NaN()} {
		if err := validateIntRange("x", v, 1, 10); err == nil || err.Error() != "x must be an integer between 1 and 10." {
			t.Errorf("validateIntRange(%v) = %v", v, err)
		}
	}
	if err := validateOption("m", "Z", "b", "a"); err == nil || err.Error() != "Invalid m: Z. Allowed values: a, b." {
		t.Errorf("validateOption = %v", err)
	}
	for in, ok := range map[any]bool{"123": true, " 42 ": true, "": false, "12a": false, "1 2": false, "-1": false, strings.Repeat("1", 21): false} {
		_, err := idArg(Args{"id": in}, "id")
		if (err == nil) != ok {
			t.Errorf("idArg(%q) = %v", in, err)
		}
	}
	if id, err := idArg(Args{}, "id"); id != "" || err != nil {
		t.Error("absent id must be empty and valid")
	}
}

func TestErrorText(t *testing.T) {
	if got := ErrorText(UserError("bad")); got != `{"error":true,"message":"bad"}` {
		t.Error(got)
	}
	if got := ErrorText(&APIError{StatusCode: 400, Detail: "api"}); got != `{"error":true,"message":"api"}` {
		t.Error(got)
	}
}

func TestSerialiseDropsNullsKeepsHTML(t *testing.T) {
	got := serialise(map[string]any{"a": nil, "b": "<x>&", "c": []any{map[string]any{"d": nil, "e": 1}}})
	if got != `{"b":"<x>&","c":[{"e":1}]}` {
		t.Error(got)
	}
}
