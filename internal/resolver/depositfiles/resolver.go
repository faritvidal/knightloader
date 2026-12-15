// Package depositfiles downloads DepositFiles links on the user's own gold
// login through the API under dfiles.com/api that the site's own sign-in
// form posts to, so they need no JDownloader. A link without a gold login
// stays with JDownloader's free mode, and so does the naming of the files in
// the link collector, since the API tells nothing about a file without a
// login.
//
// The sign-in, its Turnstile and the error words follow the site's own
// pages. The download call and the fields of its answers follow
// JDownloader's DepositFiles plugin (GPLv3), see client.go.
package depositfiles

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "depositfiles"

// Site is the domain every link is written out with, and the host a
// DepositFiles login is stored under. depositfiles.com, depositfiles.org and
// dfiles.eu send their visitors there.
const Site = "dfiles.com"

// prio is that of a premium login in JDownloader (jd.ActiveLoginPrio), which
// this login replaces, above every debrid service.
const prio = 60

// filePath is a file page, with a language before it on some links.
var filePath = regexp.MustCompile(`^(?:/[a-z]{2})?/files/([A-Za-z0-9_]+)/?$`)

// Normalize writes a DepositFiles file link of any of its domains as
// https://dfiles.com/files/ID. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != Site {
		return "", false
	}
	m := filePath.FindStringSubmatch(u.Path)
	if m == nil {
		return "", false
	}
	return "https://" + Site + "/files/" + m[1], true
}

func fileIDOf(link string) string {
	return strings.TrimPrefix(link, "https://"+Site+"/files/")
}

// Resolver claims DepositFiles file links while its backend has a gold
// login.
type Resolver struct {
	Backend *Backend
}

var (
	_ resolver.Resolver    = Resolver{}
	_ resolver.LoginHoster = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Site} }

func (r Resolver) Match(raw string) bool {
	_, ok := Normalize(raw)
	return ok && r.Backend.Ready()
}

// LoginHost is the host whose login the resolver downloads on. The
// dispatcher ranks it at that login's row.
func (Resolver) LoginHost() string { return Site }

// Resolve says what to fetch without asking DepositFiles. The backend asks
// the API when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("depositfiles: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}
