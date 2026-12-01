package gads

import (
	"context"
	"strings"
	"unicode/utf8"
)

// Keyword text limits (v26 docs).
const (
	maxKeywordChars = 80
	maxKeywordBytes = 255
	maxKeywordWords = 10
)

// keywordInvalidChars are rejected by the API (KEYWORD_HAS_INVALID_CHARS);
// "*" is valid only in negative keywords.
const keywordInvalidChars = "@%^!()={};~`<>?\\|"

var matchTypes = []string{"BROAD", "PHRASE", "EXACT"}

// manage_keywords removes keywords, hence Destructive.
var keywordTools = []Tool{
	{Name: "manage_keywords", Writes: true, Destructive: true, Handler: manageKeywords},
}

type keyword struct {
	text, matchType, bid string
}

func validateKeywordText(text string, negative bool) error {
	switch {
	case strings.TrimSpace(text) == "":
		return UserError("keyword text must not be empty.")
	case utf8.RuneCountInString(text) > maxKeywordChars:
		return errorf("keyword %q is longer than %d characters.", text, maxKeywordChars)
	case len(text) > maxKeywordBytes:
		return errorf("keyword %q is longer than %d bytes.", text, maxKeywordBytes)
	case len(strings.Fields(text)) > maxKeywordWords:
		return errorf("keyword %q has more than %d words.", text, maxKeywordWords)
	}
	invalid := keywordInvalidChars
	if !negative {
		invalid += "*"
	}
	if i := strings.IndexAny(text, invalid); i >= 0 {
		return errorf("keyword %q contains the character %q, which Google Ads does not allow.", text, text[i])
	}
	return nil
}

// keywordItems validates the keywords argument: [{text, match_type, cpc_bid}].
func keywordItems(a Args, negative bool) ([]keyword, error) {
	items, found := a["keywords"].([]any)
	if !found || len(items) == 0 {
		return nil, UserError("keywords must be a non-empty array of {text, match_type, cpc_bid}.")
	}
	out := make([]keyword, 0, len(items))
	for i, item := range items {
		m, isObject := item.(map[string]any)
		if !isObject {
			return nil, errorf("keywords[%d] must be an object {text, match_type, cpc_bid}.", i)
		}
		k := Args(m)
		kw := keyword{text: strings.TrimSpace(k.Str("text")), matchType: k.Str("match_type")}
		if err := validateKeywordText(kw.text, negative); err != nil {
			return nil, err
		}
		if err := validateOption("keywords[].match_type", kw.matchType, matchTypes...); err != nil {
			return nil, err
		}
		if negative && k.Has("cpc_bid") {
			return nil, UserError("Negative keywords have no bid: drop cpc_bid.")
		}
		var err error
		if kw.bid, err = cpcBidMicros(k, "cpc_bid"); err != nil {
			return nil, err
		}
		out = append(out, kw)
	}
	return out, nil
}

// keywordScope resolves exactly one of ad_group_id and campaign_id.
func keywordScope(a Args) (key, collection, id string, err error) {
	adGroup, err := idArg(a, "ad_group_id")
	if err != nil {
		return "", "", "", err
	}
	campaign, err := idArg(a, "campaign_id")
	if err != nil {
		return "", "", "", err
	}
	switch {
	case (adGroup == "") == (campaign == ""):
		return "", "", "", UserError("Pass exactly one of ad_group_id and campaign_id.")
	case adGroup != "":
		return "adGroup", "adGroups", adGroup, nil
	}
	return "campaign", "campaigns", campaign, nil
}

func manageKeywords(ctx context.Context, s *Server, a Args) (string, error) {
	action := a.Str("action")
	if err := validateOption("action", action, "add", "update_bid", "add_negative", "remove"); err != nil {
		return "", err
	}
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	collection, ops, err := keywordOps(a, action, cid)
	if err != nil {
		return "", err
	}
	c, err := s.client()
	if err != nil {
		return "", err
	}
	out, err := resourceMutate(ctx, c, cid, collection, ops, mutateOptsFrom(a, false))
	if err != nil {
		return "", err
	}
	return ok(out), nil
}

// keywordOps builds the operations and picks the mutate collection:
// adGroupCriteria, or campaignCriteria for campaign-level negatives.
func keywordOps(a Args, action, cid string) (string, []map[string]any, error) {
	switch action {
	case "add":
		adGroupID, err := requiredID(a, "ad_group_id")
		if err != nil {
			return "", nil, err
		}
		if a.Has("campaign_id") {
			return "", nil, UserError("add works on an ad group: pass ad_group_id only. Use add_negative for campaign negatives.")
		}
		kws, err := keywordItems(a, false)
		if err != nil {
			return "", nil, err
		}
		var ops []map[string]any
		for _, k := range kws {
			c := map[string]any{
				"adGroup": resourceName(cid, "adGroups", adGroupID),
				"status":  "PAUSED",
				"keyword": map[string]any{"text": k.text, "matchType": k.matchType},
			}
			if k.bid != "" {
				c["cpcBidMicros"] = k.bid
			}
			ops = append(ops, createOp(c))
		}
		return "adGroupCriteria", ops, nil
	case "update_bid":
		adGroupID, err := requiredID(a, "ad_group_id")
		if err != nil {
			return "", nil, err
		}
		criterionID, err := requiredID(a, "criterion_id")
		if err != nil {
			return "", nil, err
		}
		bid, err := cpcBidMicros(a, "cpc_bid")
		if err != nil {
			return "", nil, err
		}
		if bid == "" {
			return "", nil, UserError("cpc_bid is required.")
		}
		name := resourceName(cid, "adGroupCriteria", adGroupID+"~"+criterionID)
		return "adGroupCriteria", []map[string]any{updateOp(name, map[string]any{"cpcBidMicros": bid}, "cpc_bid_micros")}, nil
	case "add_negative":
		key, collection, id, err := keywordScope(a)
		if err != nil {
			return "", nil, err
		}
		kws, err := keywordItems(a, true)
		if err != nil {
			return "", nil, err
		}
		var ops []map[string]any
		for _, k := range kws {
			ops = append(ops, createOp(map[string]any{
				key:        resourceName(cid, collection, id),
				"negative": true,
				"keyword":  map[string]any{"text": k.text, "matchType": k.matchType},
			}))
		}
		if key == "campaign" {
			return "campaignCriteria", ops, nil
		}
		return "adGroupCriteria", ops, nil
	}
	// remove
	_, collection, id, err := keywordScope(a)
	if err != nil {
		return "", nil, err
	}
	criterionID, err := requiredID(a, "criterion_id")
	if err != nil {
		return "", nil, err
	}
	kind := "adGroupCriteria"
	if collection == "campaigns" {
		kind = "campaignCriteria"
	}
	return kind, []map[string]any{removeOp(resourceName(cid, kind, id+"~"+criterionID))}, nil
}
