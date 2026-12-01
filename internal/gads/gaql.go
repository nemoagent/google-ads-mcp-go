package gads

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultMaxRows = 200
	maxRowsLimit   = 10000 // the fixed Google Ads search page size
)

var selectRE = regexp.MustCompile(`(?is)^\s*select\s`)

// runQuery posts a GAQL query to googleAds:search. Page size is fixed at
// 10,000 rows by the API (pageSize is rejected), so it is never sent.
func runQuery(ctx context.Context, c API, customerID, query, pageToken string, summaryRow bool) (map[string]any, error) {
	body := map[string]any{"query": query, "searchSettings": map[string]any{"returnTotalResultsCount": true, "returnSummaryRow": summaryRow}}
	if pageToken != "" {
		body["pageToken"] = pageToken
	}
	return c.Do(ctx, "POST", "customers/"+customerID+"/googleAds:search", body)
}

// rowsResult shapes a search response: at most maxRows rows, plus paging info.
// The page token is only returned when the whole page fit, since a token
// continues after the page, not after the cut.
func rowsResult(resp map[string]any, maxRows int) map[string]any {
	rows, _ := resp["results"].([]any)
	if rows == nil {
		rows = []any{}
	}
	out := map[string]any{}
	if len(rows) > maxRows {
		out["truncated"] = true
		out["rows_in_page"] = len(rows)
		out["note"] = "Only the first max_rows rows are returned. Raise max_rows (up to 10000) or narrow the query with WHERE/LIMIT."
		rows = rows[:maxRows]
	} else if tok := resp["nextPageToken"]; tok != nil {
		out["next_page_token"] = tok
	}
	out["rows"] = rows
	out["row_count"] = len(rows)
	for from, to := range map[string]string{"totalResultsCount": "total_results_count", "fieldMask": "field_mask", "summaryRow": "summary_row"} {
		if v := resp[from]; v != nil {
			out[to] = v
		}
	}
	return out
}

// unmicros converts money in micros to account currency units: costMicros
// becomes cost, amountMicros becomes amount, cpcBidMicros becomes cpcBid and
// so on; metrics.averageCpc keeps its name.
func unmicros(v any) any {
	switch val := v.(type) {
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = unmicros(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			name, isMoney := strings.CutSuffix(k, "Micros")
			if !isMoney && k == "averageCpc" {
				name, isMoney = k, true
			}
			if micros, ok := microsValue(item); ok && isMoney && name != "" {
				out[strings.ToLower(name[:1])+name[1:]] = micros / 1e6
				continue
			}
			out[k] = unmicros(item)
		}
		return out
	}
	return v
}

// microsValue reads an int64 (JSON string or number) or double.
func microsValue(v any) (float64, bool) {
	switch n := v.(type) {
	case string:
		f, err := strconv.ParseFloat(n, 64)
		return f, err == nil
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, !math.IsNaN(n)
	}
	return 0, false
}

func limitArg(a Args, def int) (int, error) {
	n := a.Num("limit", float64(def))
	if err := validateIntRange("limit", n, 1, maxRowsLimit); err != nil {
		return 0, err
	}
	return int(n), nil
}

var statuses = []string{"ENABLED", "PAUSED", "REMOVED"}

// statusCondition filters on status; without an explicit status REMOVED rows are hidden.
func statusCondition(a Args, field string) (string, error) {
	if !a.Has("status") {
		return field + " != 'REMOVED'", nil
	}
	status := a.Str("status")
	if err := validateOption("status", status, statuses...); err != nil {
		return "", err
	}
	return field + " = '" + status + "'", nil
}

func whereClause(conds []string) string {
	if len(conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(conds, " AND ")
}

var dateRanges = []string{
	"TODAY", "YESTERDAY", "LAST_7_DAYS", "LAST_14_DAYS", "LAST_30_DAYS", "LAST_BUSINESS_WEEK",
	"THIS_WEEK_SUN_TODAY", "THIS_WEEK_MON_TODAY", "LAST_WEEK_SUN_SAT", "LAST_WEEK_MON_SUN",
	"THIS_MONTH", "LAST_MONTH",
}

// dateCondition builds the segments.date filter from date_range or
// start_date/end_date (YYYY-MM-DD); the default is LAST_30_DAYS.
func dateCondition(a Args) (string, error) {
	if a.Has("start_date") || a.Has("end_date") {
		if a.Has("date_range") {
			return "", UserError("Use either date_range or start_date/end_date, not both.")
		}
		if !a.Has("start_date") || !a.Has("end_date") {
			return "", UserError("start_date and end_date must be given together.")
		}
		start, end := a.Str("start_date"), a.Str("end_date")
		ts, err1 := time.Parse(time.DateOnly, start)
		te, err2 := time.Parse(time.DateOnly, end)
		if err1 != nil || err2 != nil {
			return "", UserError("start_date and end_date must be YYYY-MM-DD.")
		}
		if te.Before(ts) {
			return "", UserError("end_date must not be before start_date.")
		}
		return "segments.date BETWEEN '" + start + "' AND '" + end + "'", nil
	}
	r := a.StrOr("date_range", "LAST_30_DAYS")
	if err := validateOption("date_range", r, dateRanges...); err != nil {
		return "", err
	}
	return "segments.date DURING " + r, nil
}
