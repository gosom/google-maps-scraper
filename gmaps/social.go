package gmaps

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var profilePaths = map[string]*regexp.Regexp{
	"facebook.com":  regexp.MustCompile(`^[a-zA-Z0-9._-]+$`),
	"instagram.com": regexp.MustCompile(`^[a-zA-Z0-9._]+$`),
	"x.com":         regexp.MustCompile(`^[a-zA-Z0-9_]+$`),
	"linkedin.com":  regexp.MustCompile(`^(company|in|school|showcase)/[a-zA-Z0-9._-]+$`),
	"youtube.com":   regexp.MustCompile(`^(@|(channel|user|c)/)[a-zA-Z0-9._-]+$`),
	"tiktok.com":    regexp.MustCompile(`^@[a-zA-Z0-9._]+$`),
}

func profileLink(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || (u.Scheme != "" && u.Scheme != urlSchemeHTTPS && u.Scheme != urlSchemeHTTP) {
		return ""
	}

	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	if host == "twitter.com" {
		host = "x.com"
	}

	pattern := profilePaths[host]
	path := strings.Trim(u.Path, "/")

	if pattern == nil || !pattern.MatchString(path) {
		return ""
	}

	switch strings.ToLower(path) {
	case ".", "..", "share", "sharer", "sharer.php", "dialog", "login", "login.php", "profile.php",
		"intent", "home", "search", "explore", "reels", "stories", "p", "reel", "watch", "groups", "hashtag":
		return ""
	}

	return "https://" + host + "/" + path
}

func (e *Entry) collectSocialLinks(doc *goquery.Document) {
	seen := make(map[string]bool, len(e.SocialLinks))
	for _, link := range e.SocialLinks {
		seen[link] = true
	}

	doc.Find("a[href]").Each(func(_ int, anchor *goquery.Selection) {
		link := profileLink(anchor.AttrOr("href", ""))
		if link != "" && !seen[link] {
			seen[link] = true
			e.SocialLinks = append(e.SocialLinks, link)
		}
	})
}
