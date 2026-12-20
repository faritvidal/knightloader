// Package filekeeper is FileKeeper on the XFileSharing client. A file link
// sends the visitor on to the site's download page with the file's code in
// a cookie, which the client's session carries. That page holds no form:
// its script counts down from the data of a box and then posts the second
// form itself, which the client writes out as the form it would be.
//
// The patterns follow the FilekeeperNet plugin of JDownloader (GPLv3).
package filekeeper

import (
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is FileKeeper. A free download takes one connection, a premium one
// as many as asked for.
var Site = &xfs.Site{
	ID:        "filekeeper",
	Name:      "FileKeeper",
	Host:      "filekeeper.net",
	OwnLogin:  true,
	FreeConns: 1,
	Rewrite:   writeForm,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`id="dl-filename">([^<]+)<`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`>File size</p>\s*<p[^>]*>([\d.,]+)\s*([KMGT]?B)</p>`),
		}, xfs.Classic.Size),
	},
}

var (
	countdownBox   = regexp.MustCompile(`<div id="download-countdown"([^>]*)>`)
	dataAttr       = regexp.MustCompile(`data-([\w-]+)="([^"]*)"`)
	captchaContent = regexp.MustCompile(`(?s)<div id="captcha-content"[^>]*>(.*?</div>)`)
)

// writeForm puts the second form that the site's script posts in front of
// the box whose data it takes the fields from, with the captcha the script
// shows beside it.
func writeForm(page string) string {
	return countdownBox.ReplaceAllStringFunc(page, func(box string) string {
		data := map[string]string{}
		for _, m := range dataAttr.FindAllStringSubmatch(box, -1) {
			data[m[1]] = html.UnescapeString(m[2])
		}
		method := data["method"]
		if method == "" {
			method = "Free download"
		}
		var b strings.Builder
		b.WriteString(`<form method="POST" action="">`)
		for _, f := range [][2]string{{"op", "download2"}, {"id", data["code"]}, {"rand", data["rand"]}, {"referer", data["referer"]}, {"method_free", method}, {"down_direct", "1"}} {
			b.WriteString(`<input type="hidden" name="` + f[0] + `" value="` + html.EscapeString(f[1]) + `">`)
		}
		if data["has-password"] == "true" {
			b.WriteString(`<input type="password" name="password">`)
		}
		if m := captchaContent.FindStringSubmatch(page); m != nil && data["has-captcha"] == "true" {
			b.WriteString(m[1])
		}
		b.WriteString(`<span id="countdown_str">Wait <span id="countdown-number">` + html.EscapeString(data["countdown"]) + `</span> seconds</span></form>`)
		return b.String() + box
	})
}
