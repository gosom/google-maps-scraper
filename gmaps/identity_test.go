package gmaps_test

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/gosom/scrapemate"
	"github.com/stretchr/testify/require"

	"github.com/gosom/google-maps-scraper/deduper"
	"github.com/gosom/google-maps-scraper/gmaps"
)

func TestEntryIdentities(t *testing.T) {
	t.Parallel()

	const link = "https://www.google.com/maps?cid=42"

	entry := &gmaps.Entry{PlaceID: " pl ", DataID: "data", Cid: "42", Link: link + "&g_ep=tracking"}
	require.Equal(t, "place:pl", entry.Identity())
	require.Equal(t, []string{"place:pl", "data:data", "cid:42", "url:" + link}, entry.Identities())
	require.Equal(t, link+"&g_ep=tracking", entry.Link)

	entry = &gmaps.Entry{Link: "https://www.google.com/maps/search/?query=Main%20St&g_ep=x&api=1#view"}
	require.Equal(t, "url:https://www.google.com/maps/search/?query=Main%20St&api=1#view", entry.Identity())

	var missing *gmaps.Entry
	require.Empty(t, missing.Identity())
	require.Empty(t, (&gmaps.Entry{Title: "Clinic", Cid: " "}).Identities())
}

func TestPlaceMatching(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name          string
		first, second *gmaps.Entry
		match         bool
	}{
		{"missing place ID", &gmaps.Entry{PlaceID: "a", DataID: "d"}, &gmaps.Entry{DataID: "d"}, true},
		{"same place different links", &gmaps.Entry{PlaceID: "a", Link: "first"}, &gmaps.Entry{PlaceID: "a", Link: "second"}, true},
		{"conflicting place IDs", &gmaps.Entry{PlaceID: "a", Cid: "1"}, &gmaps.Entry{PlaceID: "b", Cid: "1"}, false},
		{"prefix in value", &gmaps.Entry{PlaceID: "a"}, &gmaps.Entry{DataID: "place:a"}, false},
		{"different fields", &gmaps.Entry{DataID: "42"}, &gmaps.Entry{Cid: "42"}, false},
		{"different query IDs", &gmaps.Entry{Link: "https://www.google.com/maps/search/?query_place_id=a&g_ep=x"},
			&gmaps.Entry{Link: "https://www.google.com/maps/search/?query_place_id=b&g_ep=y"}, false},
		{"same address", &gmaps.Entry{Title: "A", Address: "Main"}, &gmaps.Entry{Title: "B", Address: "Main"}, false},
		{"different branches", &gmaps.Entry{Title: "A", Address: "Main"}, &gmaps.Entry{Title: "A", Address: "Park"}, false},
		{"fallback", &gmaps.Entry{Title: "A", Address: "Main"}, &gmaps.Entry{Title: "A", Address: "Main"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			set := gmaps.NewIdentitySet()
			require.True(t, set.AddSearchResult(tc.first))
			require.Equal(t, !tc.match, set.AddSearchResult(tc.second))
		})
	}
}

func TestPlaceDiscoveryIgnoresTracking(t *testing.T) {
	t.Parallel()

	const link = "https://www.google.com/maps/place/Clinic?g_ep="

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(
		`<div role="feed"><div jsaction=""><a href="` + link + `first"></a><a href="` + link + `second"></a></div></div>`))
	require.NoError(t, err)

	job := gmaps.NewGmapJob("id", "en", "dentist", 1, false, "", 0, gmaps.WithDeduper(deduper.New()))
	_, next, err := job.Process(t.Context(), &scrapemate.Response{Document: doc})
	require.NoError(t, err)
	require.Len(t, next, 1)
	require.Equal(t, link+"first", next[0].GetURL())

	_, next, err = job.Process(t.Context(), &scrapemate.Response{Document: doc, URL: link + "redirect"})
	require.NoError(t, err)
	require.Empty(t, next)
}
