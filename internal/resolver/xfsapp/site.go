// Package xfsapp downloads from file hosters on the single-page front end of
// XFileSharing, so their links need no JDownloader. The file page there is a
// script that asks the server for each step as JSON: the file, the free
// download with its countdown and captcha, and the link. The client asks the
// same questions. The client downloads for free only, so a premium login
// stays with JDownloader or a debrid service.
//
// Each hoster is a Site. Their answers are the script's own, so a site is
// little more than its domain.
package xfsapp

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
)

// Site is one hoster on the front end.
type Site struct {
	// ID is the routing id of the hoster's resolver and backend.
	ID string
	// Name is what notes and errors call the hoster.
	Name string
	// Host is the domain links are written out with. Its alias domains come
	// from hostalias.
	Host string
}

var (
	Moondl   = &Site{ID: "moondl", Name: "MoonDL", Host: "moondl.com"}
	Anonfile = &Site{ID: "anonfile", Name: "Anonfile", Host: "anonfile.de"}
)

// Sites are the hosters KnightLoader downloads from with this package.
var Sites = []*Site{Moondl, Anonfile}

// Origin is where the site answers.
func (s *Site) Origin() string { return "https://" + s.Host }

// filePath is a file's code, twelve letters and digits, with the file name
// after it or ".html", as the front end's own routes read it.
var filePath = regexp.MustCompile(`^/([0-9A-Za-z]{12})(?:/[^/]+|\.html?)?/?$`)

// code is the file code of a link of the site, "" for anything else.
func (s *Site) code(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != s.Host {
		return ""
	}
	m := filePath.FindStringSubmatch(u.Path)
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1])
}

// Normalize writes a file link of the site, with or without the file name
// after the code, as Origin()/CODE. It reports false for anything else.
func (s *Site) Normalize(raw string) (string, bool) {
	c := s.code(raw)
	if c == "" {
		return "", false
	}
	return s.Origin() + "/" + c, true
}
