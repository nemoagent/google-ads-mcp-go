package gads

import (
	"context"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxAdGroupNameLen = 255

var adGroupTools = []Tool{
	{Name: "manage_ad_groups", Writes: true, Handler: manageAdGroups},
}

// cpcBidMicros reads an optional CPC bid in account currency units and
// returns it as whole micros ("" when absent).
func cpcBidMicros(a Args, name string) (string, error) {
	if !a.Has(name) {
		return "", nil
	}
	v := a.Num(name, 0)
	if math.IsNaN(v) || toMicros(v) < 1 {
		return "", errorf("%s must be greater than 0 (account currency units).", name)
	}
	return strconv.FormatInt(toMicros(v), 10), nil
}

func adGroupName(a Args, required bool) (string, error) {
	name := strings.TrimSpace(a.Str("name"))
	if name == "" {
		if required || a.Has("name") {
			return "", UserError("name must not be empty.")
		}
		return "", nil
	}
	if utf8.RuneCountInString(name) > maxAdGroupNameLen {
		return "", errorf("name must be at most %d characters.", maxAdGroupNameLen)
	}
	return name, nil
}

func manageAdGroups(ctx context.Context, s *Server, a Args) (string, error) {
	action := a.Str("action")
	if err := validateOption("action", action, "create", "update"); err != nil {
		return "", err
	}
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	name, err := adGroupName(a, action == "create")
	if err != nil {
		return "", err
	}
	bid, err := cpcBidMicros(a, "cpc_bid")
	if err != nil {
		return "", err
	}
	var op map[string]any
	if action == "create" {
		campaignID, err := requiredID(a, "campaign_id")
		if err != nil {
			return "", err
		}
		group := map[string]any{
			"name":     name,
			"campaign": resourceName(cid, "campaigns", campaignID),
			"type":     "SEARCH_STANDARD",
			"status":   "PAUSED",
		}
		if bid != "" {
			group["cpcBidMicros"] = bid
		}
		op = createOp(group)
	} else {
		id, err := requiredID(a, "ad_group_id")
		if err != nil {
			return "", err
		}
		fields := map[string]any{}
		var mask []string
		if name != "" {
			fields["name"] = name
			mask = append(mask, "name")
		}
		if bid != "" {
			fields["cpcBidMicros"] = bid
			mask = append(mask, "cpc_bid_micros")
		}
		if len(mask) == 0 {
			return "", UserError("Nothing to update: pass name and/or cpc_bid. Use set_status to change the status.")
		}
		op = updateOp(resourceName(cid, "adGroups", id), fields, mask...)
	}
	c, err := s.client()
	if err != nil {
		return "", err
	}
	out, err := resourceMutate(ctx, c, cid, "adGroups", []map[string]any{op}, mutateOptsFrom(a, false))
	if err != nil {
		return "", err
	}
	return ok(out), nil
}
