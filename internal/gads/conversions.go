package gads

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// maxClickConversions is the per-request limit of uploadClickConversions.
const maxClickConversions = 2000

// conversionTimeRE is "yyyy-mm-dd hh:mm:ss+|-hh:mm"; the zone is mandatory.
var conversionTimeRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}[+-]\d{2}:\d{2}$`)

var (
	currencyRE = regexp.MustCompile(`^[A-Z]{3}$`)
	actionRE   = regexp.MustCompile(`^customers/\d{10}/conversionActions/\d+$`)
	consentOK  = []string{"GRANTED", "DENIED", "UNKNOWN"}
)

var conversionTools = []Tool{
	{Name: "manage_conversions", Handler: manageConversions},
	{Name: "upload_click_conversions", Writes: true, Handler: uploadClickConversions},
}

// conversionAction accepts a numeric id or a full resource name.
func conversionAction(a Args, cid string) (string, error) {
	v := strings.TrimSpace(a.Str("conversion_action"))
	switch {
	case idRE.MatchString(v):
		return resourceName(cid, "conversionActions", v), nil
	case actionRE.MatchString(v):
		return v, nil
	}
	return "", UserError("conversion_action must be a conversion action id or customers/{id}/conversionActions/{id}.")
}

// clickConversion validates one entry. Errors never repeat click ids.
func clickConversion(i int, m map[string]any, action string) (map[string]any, error) {
	k := Args(m)
	out := map[string]any{"conversionAction": action}
	ids := 0
	for _, id := range []string{"gclid", "gbraid", "wbraid"} {
		if v := k.Str(id); v != "" {
			out[id] = v
			ids++
		}
	}
	if ids == 0 {
		return nil, errorf("conversions[%d] needs at least one of gclid, gbraid, wbraid.", i)
	}
	when := k.Str("conversion_date_time")
	if !conversionTimeRE.MatchString(when) {
		return nil, errorf("conversions[%d].conversion_date_time must look like \"2026-06-01 14:30:00-04:00\" (time zone required).", i)
	}
	out["conversionDateTime"] = when
	if k.Has("conversion_value") {
		v := k.Num("conversion_value", 0)
		if math.IsNaN(v) || v < 0 {
			return nil, errorf("conversions[%d].conversion_value must be a number >= 0 (plain currency units, not micros).", i)
		}
		out["conversionValue"] = v
	}
	if k.Has("currency_code") {
		if !currencyRE.MatchString(k.Str("currency_code")) {
			return nil, errorf("conversions[%d].currency_code must be an ISO 4217 code such as USD.", i)
		}
		out["currencyCode"] = k.Str("currency_code")
	}
	if k.Has("order_id") {
		if k.Str("order_id") == "" || utf8.RuneCountInString(k.Str("order_id")) > 128 {
			return nil, errorf("conversions[%d].order_id must be 1 to 128 characters.", i)
		}
		out["orderId"] = k.Str("order_id")
	}
	if consent, has := m["consent"].(map[string]any); has {
		c := map[string]any{}
		for arg, field := range map[string]string{"ad_user_data": "adUserData", "ad_personalization": "adPersonalization"} {
			if v := Args(consent).Str(arg); v != "" {
				if err := validateOption("consent."+arg, v, consentOK...); err != nil {
					return nil, err
				}
				c[field] = v
			}
		}
		out["consent"] = c
	}
	return out, nil
}

func uploadClickConversions(ctx context.Context, s *Server, a Args) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	action, err := conversionAction(a, cid)
	if err != nil {
		return "", err
	}
	items, _ := a["conversions"].([]any)
	if len(items) == 0 || len(items) > maxClickConversions {
		return "", errorf("conversions must hold 1 to %d items.", maxClickConversions)
	}
	conversions := make([]any, 0, len(items))
	for i, item := range items {
		m, isObject := item.(map[string]any)
		if !isObject {
			return "", errorf("conversions[%d] must be an object.", i)
		}
		conv, err := clickConversion(i, m, action)
		if err != nil {
			return "", err
		}
		conversions = append(conversions, conv)
	}
	body := map[string]any{"conversions": conversions, "partialFailure": true}
	if a.True("validate_only") {
		body["validateOnly"] = true
	}
	c, err := s.client()
	if err != nil {
		return "", err
	}
	out, err := c.Do(ctx, "POST", "customers/"+cid+":uploadClickConversions", body)
	if err != nil {
		return "", err
	}
	if out == nil {
		out = map[string]any{}
	}
	if a.True("validate_only") {
		out["validate_only"] = true
	}
	out["submitted"] = len(conversions)
	return okTrimmed(withPartialFailure(out)), nil
}

// conversionStatuses are the ConversionActionStatus values a filter may use.
var conversionStatuses = []string{"ENABLED", "HIDDEN", "REMOVED"}

// conversionStatsMetrics are the only metrics compatible with
// segments.conversion_action; clicks, cost, impressions and ctr are not.
const conversionStatsMetrics = "metrics.conversions, metrics.conversions_value, metrics.all_conversions, metrics.all_conversions_value"

const (
	conversionActionFields = "conversion_action.id, conversion_action.name, conversion_action.status, conversion_action.type, " +
		"conversion_action.category, conversion_action.origin, conversion_action.primary_for_goal, " +
		"conversion_action.counting_type, conversion_action.resource_name"
	uploadClientFields = "offline_conversion_upload_client_summary.resource_name, offline_conversion_upload_client_summary.client, " +
		"offline_conversion_upload_client_summary.status, offline_conversion_upload_client_summary.total_event_count, " +
		"offline_conversion_upload_client_summary.successful_event_count, offline_conversion_upload_client_summary.pending_event_count, " +
		"offline_conversion_upload_client_summary.success_rate, offline_conversion_upload_client_summary.pending_rate, " +
		"offline_conversion_upload_client_summary.last_upload_date_time, offline_conversion_upload_client_summary.alerts, " +
		"offline_conversion_upload_client_summary.daily_summaries"
	uploadActionFields = "offline_conversion_upload_conversion_action_summary.resource_name, offline_conversion_upload_conversion_action_summary.client, " +
		"offline_conversion_upload_conversion_action_summary.conversion_action_id, offline_conversion_upload_conversion_action_summary.conversion_action_name, " +
		"offline_conversion_upload_conversion_action_summary.status, offline_conversion_upload_conversion_action_summary.total_event_count, " +
		"offline_conversion_upload_conversion_action_summary.successful_event_count, offline_conversion_upload_conversion_action_summary.pending_event_count, " +
		"offline_conversion_upload_conversion_action_summary.last_upload_date_time, offline_conversion_upload_conversion_action_summary.alerts, " +
		"offline_conversion_upload_conversion_action_summary.daily_summaries"
)

// manageConversions is the read-only conversion diagnostics tool.
func manageConversions(ctx context.Context, s *Server, a Args) (string, error) {
	action := a.Str("action")
	if err := validateOption("action", action, "list_actions", "get_stats", "upload_summary"); err != nil {
		return "", err
	}
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	limit, err := limitArg(a, 200)
	if err != nil {
		return "", err
	}
	var query string
	switch action {
	case "list_actions":
		query, err = listActionsQuery(a, limit)
	case "get_stats":
		query, err = conversionStatsQuery(a, cid, limit)
	default:
		query, err = uploadSummaryQuery(a, limit)
	}
	if err != nil {
		return "", err
	}
	c, err := s.client()
	if err != nil {
		return "", err
	}
	resp, err := runQuery(ctx, c, cid, query, "", false)
	if err != nil {
		return "", err
	}
	out := rowsResult(resp, limit)
	out["action"] = action
	out["customer_id"] = cid
	out["query"] = query
	if out["row_count"] == limit {
		out["limit_reached"] = true
	}
	return okTrimmed(out), nil
}

func listActionsQuery(a Args, limit int) (string, error) {
	cond := "conversion_action.status != 'REMOVED'"
	if a.Has("status") {
		status := a.Str("status")
		if err := validateOption("status", status, conversionStatuses...); err != nil {
			return "", err
		}
		cond = "conversion_action.status = '" + status + "'"
	}
	return "SELECT " + conversionActionFields + " FROM conversion_action" + whereClause([]string{cond}) +
		" ORDER BY conversion_action.id LIMIT " + strconv.Itoa(limit), nil
}

func conversionStatsQuery(a Args, cid string, limit int) (string, error) {
	level := a.StrOr("level", "campaign")
	if err := validateOption("level", level, "customer", "campaign", "ad_group"); err != nil {
		return "", err
	}
	spec := levels[level]
	if a.Has("campaign_id") && !spec.campaignID || a.Has("ad_group_id") && !spec.adGroupID {
		return "", errorf("campaign_id/ad_group_id filters are not available at level %s.", level)
	}
	date, err := dateCondition(a)
	if err != nil {
		return "", err
	}
	conds := []string{date}
	for _, f := range [][2]string{{"campaign_id", "campaign.id"}, {"ad_group_id", "ad_group.id"}} {
		id, err := idArg(a, f[0])
		if err != nil {
			return "", err
		}
		if id != "" {
			conds = append(conds, f[1]+" = "+id)
		}
	}
	id, err := idArg(a, "conversion_action_id")
	if err != nil {
		return "", err
	}
	if id != "" {
		conds = append(conds, "segments.conversion_action = '"+resourceName(cid, "conversionActions", id)+"'")
	}
	fields := spec.fields + ", segments.conversion_action, segments.conversion_action_name"
	order := "metrics.conversions DESC"
	if a.True("segment_by_date") {
		fields += ", segments.date"
		order = "segments.date, " + order
	}
	return "SELECT " + fields + ", " + conversionStatsMetrics + " FROM " + spec.from + whereClause(conds) +
		" ORDER BY " + order + " LIMIT " + strconv.Itoa(limit), nil
}

// uploadSummaryQuery reads the customer-level upload summary, or the
// per-conversion-action one when conversion_action_id is given.
func uploadSummaryQuery(a Args, limit int) (string, error) {
	id, err := idArg(a, "conversion_action_id")
	if err != nil {
		return "", err
	}
	if id == "" {
		return "SELECT " + uploadClientFields + " FROM offline_conversion_upload_client_summary LIMIT " + strconv.Itoa(limit), nil
	}
	return "SELECT " + uploadActionFields + " FROM offline_conversion_upload_conversion_action_summary" +
		" WHERE offline_conversion_upload_conversion_action_summary.conversion_action_id = " + id + " LIMIT " + strconv.Itoa(limit), nil
}
