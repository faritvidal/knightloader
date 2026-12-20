// Package datanodes is DataNodes on the XFileSharing client. The second form
// is no form on the page but the data of a script's element, which posts it
// as multipart/form-data with a header of its own and is answered with JSON.
// The client reads the element as the form it stands for and the JSON as the
// page the script makes of it.
//
// The patterns follow the DatanodesTo plugin of JDownloader (GPLv3).
package datanodes

import (
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is DataNodes. A free download takes one connection, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:          "datanodes",
	Name:        "DataNodes",
	Host:        "datanodes.to",
	OwnLogin:    true,
	FreeConns:   1,
	ReadAccount: readAccount,
	Adjust:      adjust,
	Rewrite:     rewrite,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<h1 class="dl-fname[^"]*"[^>]*title="([^"]+)"`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="meta-row[^"]*">\s*<span><b>([\d.,]+)\s*([KMGT]?B)</b>`),
		}, xfs.Classic.Size),
		Gone: regexp.MustCompile(`(?i)>\s*(?:This file is not available|No file at this link)\s*<|>\s*File Not Found\s*<`),
		Link: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<a class="dn-file" href="([^"]+)"`),
		}, xfs.Classic.Link),
	},
}

// adjust sends the second form the way the site's script does. Without the
// header the site turns the answer to the captcha down.
func adjust(f *xfs.Form, _ string) {
	if f.Op == "download2" {
		f.Multipart = true
		f.Header = http.Header{"X-Dn-Dl": {"1"}}
	}
}

var (
	countdownElement = regexp.MustCompile(`(?s)<download-countdown\b(.*?)>`)
	elementAttr      = regexp.MustCompile(`(:?[\w-]+)="([^"]*)"`)
)

// rewrite writes the countdown element as the second form and the JSON answer
// to that form as the page with the link or the refusal.
func rewrite(page string) string {
	if body := strings.TrimSpace(page); strings.HasPrefix(body, "{") {
		return answer(body)
	}
	return countdownElement.ReplaceAllStringFunc(page, func(el string) string {
		attr := map[string]string{}
		for _, m := range elementAttr.FindAllStringSubmatch(el, -1) {
			attr[m[1]] = html.UnescapeString(m[2])
		}
		var b strings.Builder
		b.WriteString(`<form method="POST" action="">`)
		fields := [][2]string{{"op", "download2"}, {"id", attr["code"]}, {"rand", attr["rand"]}, {"referer", attr["referer"]},
			{"method_free", attr["free-method"]}, {"method_premium", attr["premium-method"]}, {"g_captch__a", "1"}}
		if attr["dl-token"] != "" {
			fields = append(fields, [2]string{"dl_token", attr["dl-token"]})
		}
		for _, f := range fields {
			b.WriteString(`<input type="hidden" name="` + f[0] + `" value="` + html.EscapeString(f[1]) + `">`)
		}
		if attr[":has-password"] == "true" {
			b.WriteString(`<input type="password" name="password">`)
		}
		if attr[":has-captcha"] == "true" {
			b.WriteString(attr["captcha-html"])
		}
		b.WriteString(`<span id="countdown_str">Wait <span id="countdown-number">` + html.EscapeString(attr[":countdown"]) + `</span> seconds</span></form>`)
		return b.String() + el
	})
}

// answer reads the script's JSON. A failed robot check asks for a reload,
// which is a wrong answer to the captcha.
func answer(body string) string {
	var a struct {
		URL    string `json:"url"`
		Error  string `json:"error"`
		Reload any    `json:"reload"`
	}
	if json.Unmarshal([]byte(body), &a) != nil {
		return body
	}
	switch {
	case a.URL != "":
		link := a.URL
		if !strings.Contains(link, "://") {
			link, _ = url.PathUnescape(link)
		}
		return `<a class="dn-file" href="` + html.EscapeString(link) + `">Download</a>`
	case a.Reload != nil:
		return `<div class="err">Wrong captcha</div>`
	default:
		return `<div class="err">` + html.EscapeString(a.Error) + `</div>`
	}
}

var validUntil = regexp.MustCompile(`Valid until\s*<span[^>]*>\s*([^<]+?)\s*</span>`)

// readAccount reads the day a premium plan runs out from "Valid until", which
// names it as "Jan 2, 2006".
func readAccount(body string, now time.Time) xfs.Account {
	a := xfs.ReadAccount(body, now)
	m := validUntil.FindStringSubmatch(body)
	if m == nil {
		return a
	}
	until, err := time.Parse("Jan 2, 2006", m[1])
	if err != nil {
		until = xfs.ParseExpiry(m[1])
	} else {
		until = until.Add(24*time.Hour - time.Second)
	}
	a.Expires = until
	a.Premium = until.After(now)
	return a
}
