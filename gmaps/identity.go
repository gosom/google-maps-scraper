package gmaps

import (
	"net/url"
	"slices"
	"strings"
)

// Identity returns the preferred typed place key, or "" without a stable identifier.
func (e *Entry) Identity() string {
	keys := e.Identities()
	if len(keys) == 0 {
		return ""
	}

	return keys[0]
}

// Identities returns exact place keys in preference order. The prefixes keep
// identifiers from different fields distinct even when their values coincide.
func (e *Entry) Identities() []string {
	if e == nil {
		return nil
	}

	keys := make([]string, 0, 4) // Place ID, data ID, CID and link.
	if id := strings.TrimSpace(e.PlaceID); id != "" {
		keys = append(keys, "place:"+id)
	}

	if id := strings.TrimSpace(e.DataID); id != "" {
		keys = append(keys, "data:"+id)
	}

	if id := strings.TrimSpace(e.Cid); id != "" {
		keys = append(keys, "cid:"+id)
	}

	if link := strings.TrimSpace(e.Link); link != "" {
		keys = append(keys, "url:"+placeURLKey(link))
	}

	return keys
}

// Maps feed URLs carry stable IDs even when the display name or coordinates change.
func discoveredPlace(inputID, link string) *Entry {
	entry := &Entry{ID: inputID, Link: link}

	u, err := url.Parse(link)
	if err != nil || !isGoogleMapsURL(link) {
		return entry
	}

	_, data, _ := strings.Cut(u.Path, "/data=")
	for field := range strings.SplitSeq(data, "!") {
		if id, ok := strings.CutPrefix(field, "19s"); ok && id != "" {
			entry.PlaceID = id
		}

		if id, ok := strings.CutPrefix(field, "1s"); ok {
			if cid := cidFromDataID(id); cid != "" {
				entry.DataID, entry.Cid = id, cid
			}
		}
	}

	return entry
}

// placeURLKey ignores Maps tracking only for comparisons. The original URL
// is still used for navigation and export.
func placeURLKey(link string) string {
	if !strings.Contains(link, "g_ep=") || !isGoogleMapsURL(link) {
		return link
	}

	base, fragment, _ := strings.Cut(link, "#")

	path, query, ok := strings.Cut(base, "?")
	if !ok {
		return link
	}

	params := slices.DeleteFunc(strings.Split(query, "&"), func(param string) bool {
		return strings.HasPrefix(param, "g_ep=")
	})
	if len(params) > 0 {
		path += "?" + strings.Join(params, "&")
	}

	if fragment != "" {
		path += "#" + fragment
	}

	return path
}
