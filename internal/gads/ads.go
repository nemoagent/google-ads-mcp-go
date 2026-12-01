package gads

import (
	"context"
	"strings"
	"unicode/utf8"
)

// Responsive search ad limits (v26 docs).
const (
	minHeadlines, maxHeadlines       = 3, 15
	minDescriptions, maxDescriptions = 2, 4
	maxHeadlineLen                   = 30
	maxDescriptionLen                = 90
	maxPathLen                       = 15
	maxFinalURLBytes                 = 2047
)

var (
	headlinePins    = []string{"HEADLINE_1", "HEADLINE_2", "HEADLINE_3"}
	descriptionPins = []string{"DESCRIPTION_1", "DESCRIPTION_2"}
)

var adTools = []Tool{
	{Name: "create_responsive_search_ad", Writes: true, Handler: createResponsiveSearchAd},
	{Name: "update_responsive_search_ad", Writes: true, Handler: updateResponsiveSearchAd},
}

// textAssets validates an RSA text list. Items are plain strings or objects
// {text, pinned_field}; the result is the API's [{text, pinnedField?}].
func textAssets(a Args, name string, minItems, maxItems, maxLen int, pins []string) ([]any, error) {
	items, ok := a[name].([]any)
	if !ok || len(items) < minItems || len(items) > maxItems {
		return nil, errorf("%s must be an array of %d to %d items.", name, minItems, maxItems)
	}
	seen := map[string]bool{}
	out := make([]any, 0, len(items))
	for i, item := range items {
		var text, pin string
		switch v := item.(type) {
		case string:
			text = v
		case map[string]any:
			text, pin = Args(v).Str("text"), Args(v).Str("pinned_field")
		}
		if strings.TrimSpace(text) == "" {
			return nil, errorf("%s[%d] needs a non-empty text.", name, i)
		}
		if n := utf8.RuneCountInString(text); n > maxLen {
			return nil, errorf("%s[%d] is %d characters, the limit is %d.", name, i, n, maxLen)
		}
		if seen[text] {
			return nil, errorf("%s[%d] duplicates another item.", name, i)
		}
		seen[text] = true
		asset := map[string]any{"text": text}
		if pin != "" {
			if err := validateOption(name+"[].pinned_field", pin, pins...); err != nil {
				return nil, err
			}
			asset["pinnedField"] = pin
		}
		out = append(out, asset)
	}
	return out, nil
}

func finalURLs(a Args) ([]any, error) {
	items, ok := a["final_urls"].([]any)
	if !ok || len(items) == 0 {
		return nil, UserError("final_urls must be a non-empty array of URLs.")
	}
	for _, item := range items {
		u, _ := item.(string)
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			return nil, UserError("final_urls items must be URLs starting with http:// or https://.")
		}
		if len(u) > maxFinalURLBytes {
			return nil, errorf("final_urls items must be at most %d bytes.", maxFinalURLBytes)
		}
	}
	return items, nil
}

// adPaths validates the path1 and path2 that were passed.
func adPaths(a Args) (map[string]any, error) {
	paths := map[string]any{}
	for _, k := range []string{"path1", "path2"} {
		if !a.Has(k) {
			continue
		}
		p := a.Str(k)
		if utf8.RuneCountInString(p) > maxPathLen {
			return nil, errorf("%s must be at most %d characters.", k, maxPathLen)
		}
		paths[k] = p
	}
	if a.Has("path1") && a.Str("path1") == "" && a.Str("path2") != "" {
		return nil, UserError("path2 requires path1.")
	}
	return paths, nil
}

func createResponsiveSearchAd(ctx context.Context, s *Server, a Args) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	adGroupID, err := requiredID(a, "ad_group_id")
	if err != nil {
		return "", err
	}
	urls, err := finalURLs(a)
	if err != nil {
		return "", err
	}
	headlines, err := textAssets(a, "headlines", minHeadlines, maxHeadlines, maxHeadlineLen, headlinePins)
	if err != nil {
		return "", err
	}
	descriptions, err := textAssets(a, "descriptions", minDescriptions, maxDescriptions, maxDescriptionLen, descriptionPins)
	if err != nil {
		return "", err
	}
	paths, err := adPaths(a)
	if err != nil {
		return "", err
	}
	if a.Str("path2") != "" && a.Str("path1") == "" {
		return "", UserError("path2 requires path1.")
	}
	rsa := map[string]any{"headlines": headlines, "descriptions": descriptions}
	for k, v := range paths {
		rsa[k] = v
	}
	op := createOp(map[string]any{
		"adGroup": resourceName(cid, "adGroups", adGroupID),
		"status":  "PAUSED",
		"ad":      map[string]any{"finalUrls": urls, "responsiveSearchAd": rsa},
	})
	c, err := s.client()
	if err != nil {
		return "", err
	}
	out, err := resourceMutate(ctx, c, cid, "adGroupAds", []map[string]any{op}, mutateOptsFrom(a, false))
	if err != nil {
		return "", err
	}
	return ok(out), nil
}

// updateResponsiveSearchAd edits ad text through ads:mutate; the ad inside an
// AdGroupAd is immutable. Passed lists replace the existing ones entirely.
func updateResponsiveSearchAd(ctx context.Context, s *Server, a Args) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	adID, err := requiredID(a, "ad_id")
	if err != nil {
		return "", err
	}
	fields := map[string]any{}
	rsa := map[string]any{}
	var mask []string
	if a.Has("final_urls") {
		if fields["finalUrls"], err = finalURLs(a); err != nil {
			return "", err
		}
		mask = append(mask, "final_urls")
	}
	if a.Has("headlines") {
		if rsa["headlines"], err = textAssets(a, "headlines", minHeadlines, maxHeadlines, maxHeadlineLen, headlinePins); err != nil {
			return "", err
		}
		mask = append(mask, "responsive_search_ad.headlines")
	}
	if a.Has("descriptions") {
		if rsa["descriptions"], err = textAssets(a, "descriptions", minDescriptions, maxDescriptions, maxDescriptionLen, descriptionPins); err != nil {
			return "", err
		}
		mask = append(mask, "responsive_search_ad.descriptions")
	}
	paths, err := adPaths(a)
	if err != nil {
		return "", err
	}
	for _, k := range []string{"path1", "path2"} {
		if v, found := paths[k]; found {
			rsa[k] = v
			mask = append(mask, "responsive_search_ad."+k)
		}
	}
	if len(mask) == 0 {
		return "", UserError("Nothing to update: pass final_urls, headlines, descriptions, path1 or path2.")
	}
	if len(rsa) > 0 {
		fields["responsiveSearchAd"] = rsa
	}
	c, err := s.client()
	if err != nil {
		return "", err
	}
	op := updateOp(resourceName(cid, "ads", adID), fields, mask...)
	out, err := resourceMutate(ctx, c, cid, "ads", []map[string]any{op}, mutateOptsFrom(a, false))
	if err != nil {
		return "", err
	}
	return ok(out), nil
}
