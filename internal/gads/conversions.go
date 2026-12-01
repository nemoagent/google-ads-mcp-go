package gads

import (
	"context"
	"math"
	"regexp"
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
