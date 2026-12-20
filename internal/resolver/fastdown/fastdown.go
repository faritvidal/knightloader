// Package fastdown is Fast Down on the XFileSharing client. A file link
// sends the visitor on to the site's download page with the file's code in
// a cookie, which the client's session carries, and the page of a deleted
// file comes back empty, without even a name in its title. The second form
// counts down half a minute, asks for a Turnstile captcha and wants a
// random number its script puts in.
//
// The patterns follow the FastDownCom plugin of JDownloader (GPLv3).
package fastdown

import (
	"math/rand/v2"
	"regexp"
	"strconv"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Fast Down. A free download takes one connection, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:        "fastdown",
	Name:      "Fast Down",
	Host:      "down.fast-down.com",
	OwnLogin:  true,
	FreeConns: 1,
	Adjust:    fillRandom,
	Patterns: xfs.Patterns{
		Gone: regexp.MustCompile(`<title>\s*Download\s*</title>|>\s*File Not Found\s*<`),
	},
}

// randomField is the script that puts a random number into the second form,
// up to the bound it names.
var randomField = regexp.MustCompile(`Math\.random\(\) \* (\d+)\)`)

// fillRandom puts a number into the field of the second form that the
// site's script fills before the form goes in.
func fillRandom(f *xfs.Form, page string) {
	if !f.Fields.Has("ddon1") {
		return
	}
	bound := 2041414
	if m := randomField.FindStringSubmatch(page); m != nil {
		bound, _ = strconv.Atoi(m[1])
	}
	f.Fields.Set("ddon1", strconv.Itoa(rand.IntN(max(bound, 1))+1))
}
