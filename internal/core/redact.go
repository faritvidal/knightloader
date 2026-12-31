package core

import (
	"cmp"
	"net/url"
	"regexp"
	"strings"
)

// Redacted is t without the credentials it carries, as a caller that may not
// see them gets it: a member of the phrase group or an API token without the
// admin right. The passwords go, and the addresses keep what names the file
// but lose a sign-in and the values of secret query arguments. A tracker keeps
// only its host, since a private tracker puts the member's passkey in the path.
func (t Task) Redacted() any { return t.WithoutCredentials() }

// WithoutCredentials is Redacted with its type. Every field that can hold an
// address goes through RedactText, the name among them, since a link that
// names no file keeps its address as the name.
func (t Task) WithoutCredentials() Task {
	t.Password = ""
	t.DownloadPassword = ""
	t.URL = RedactURL(t.URL)
	t.Source = RedactURL(t.Source)
	for _, s := range []*string{&t.Name, &t.Package, &t.Filename, &t.Comment, &t.Error, &t.SkipReason, &t.Note, &t.ProbeError} {
		*s = RedactText(*s)
	}
	if t.Declined != nil {
		d := *t.Declined
		d.Reason = RedactText(d.Reason)
		t.Declined = &d
	}
	t.ErrorParams = RedactValues(t.ErrorParams)
	t.RejectParams = RedactValues(t.RejectParams)
	t.SkipParams = RedactValues(t.SkipParams)
	if t.Trackers != nil {
		trackers := make([]string, len(t.Trackers))
		for i, tr := range t.Trackers {
			trackers[i] = HostOf(tr)
		}
		t.Trackers = trackers
	}
	return t
}

// userinfo matches the sign-in of an address, up to the last @ before the
// path, so a password holding an @ or a quote goes whole.
var userinfo = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*://)[^/?#]*@`)

// secretArgs are query arguments whose value is a credential on the hosters,
// trackers, indexers and storage services links come from: "r" is a Newznab
// feed's API key and "tp" a tracker's passkey. secretEnding catches the rest.
var secretArgs = map[string]bool{
	"auth": true, "jwt": true, "pass": true, "pw": true, "pwd": true, "r": true, "sid": true, "sig": true,
	"torrent_pass": true, "tp": true,
}

// secretEnding matches the names that say what they hold, such as rsskey,
// access_token, X-Amz-Signature or X-Goog-Credential.
var secretEnding = regexp.MustCompile(`(?:key|token|signature|secret|credential|password)$`)

// pathSecrets are services that put a credential in the path of an address:
// Telegram's bot token, a Discord webhook's token and a TorrentLeech feed's
// or download link's key. The path segment after the match is replaced.
var pathSecrets = regexp.MustCompile(`(?i)^([a-z][a-z0-9+.-]*://(?:api\.telegram\.org/bot|(?:[a-z0-9-]+\.)?discord(?:app)?\.com/api(?:/v\d+)?/webhooks/[^/?#]+/|rss24h\.torrentleech\.org/|rss\.torrentleech\.org/|(?:www\.)?torrentleech\.org/rss/download/[^/?#]+/))[^/?#]+`)

// trackerKey is a member's key in the path of a tracker's download, feed or
// announce address, a run of 32 to 39 letters and digits. An info hash has 40
// and names the torrent, so it stays.
var trackerKey = regexp.MustCompile(`(?i)^([a-z][a-z0-9+.-]*://[^/?#]+/(?:[^?#]*/)?(?:torrents?|rss|announce)/(?:[^?#]*[/.])?)[0-9a-z]{32,39}([/.?#]|$)`)

// passkeyAnnounce matches the same key in front of the word announce.
var passkeyAnnounce = regexp.MustCompile(`(?i)^([a-z][a-z0-9+.-]*://[^/?#]+/(?:[^?#]*/)?)[0-9a-z]{32,39}(/announce)`)

// smashLink is a transfer on Smash, whose "e" argument is the address of the
// person it was sent to.
var smashLink = regexp.MustCompile(`(?i)^https?://(?:[a-z0-9-]+\.)*fromsmash\.com(?:[:/]|$)`)

// slackHook matches a Slack webhook, whose whole path after the kind is the
// credential.
var slackHook = regexp.MustCompile(`(?i)^([a-z][a-z0-9+.-]*://hooks\.slack\.com/(?:services|workflows|triggers)/)[^?#]+`)

// magnetAddresses are the arguments of a magnet link that name an address a
// client fetches from: trackers, the exact and the acceptable source, and web
// seeds. A private tracker or a seedbox puts a passkey in their path.
var magnetAddresses = map[string]bool{"tr": true, "xs": true, "as": true, "ws": true}

// RedactURL is address s without a sign-in and with the value of every secret
// query argument, and a token a known service puts in the path, replaced. In a
// magnet link the addresses keep their host alone, as trackers do in
// WithoutCredentials. An argument that is itself an address, as a redirect or
// a proxy takes one, is redacted the same way. Arguments may be separated by
// "&" or ";". Anything that is not an address comes back as it is.
func RedactURL(s string) string { return hide(s, "redacted", "$1", 0) }

// MaskURL is RedactURL with every hidden part shown as an ellipsis, sign-in
// included, so a member who edits the address can still see where the
// credentials were.
func MaskURL(s string) string { return hide(s, "…", "${1}…@", 0) }

// maxNested is how many addresses inside one another are looked into. Each
// level is escaped again on the way out, so without a limit a single link
// could keep a log line busy for hours.
const maxNested = 3

// hide is RedactURL with mark in place of each hidden value and signIn as
// the replacement for a sign-in. depth counts the addresses s sits inside.
func hide(s, mark, signIn string, depth int) string {
	s = userinfo.ReplaceAllString(s, signIn)
	s = pathSecrets.ReplaceAllString(s, "${1}"+mark)
	s = trackerKey.ReplaceAllString(s, "${1}"+mark+"${2}")
	s = passkeyAnnounce.ReplaceAllString(s, "${1}"+mark+"${2}")
	s = slackHook.ReplaceAllString(s, "${1}"+mark)
	head, query, ok := strings.Cut(s, "?")
	if !ok {
		return s
	}
	query, fragment, hasFragment := strings.Cut(query, "#")
	magnet := strings.HasPrefix(strings.ToLower(head), "magnet:")
	smash := smashLink.MatchString(head)
	var out strings.Builder
	out.WriteString(head + "?")
	for query != "" {
		end := strings.IndexAny(query, "&;")
		arg, sep := query, ""
		if end >= 0 {
			arg, sep, query = query[:end], query[end:end+1], query[end+1:]
		} else {
			query = ""
		}
		key, value, _ := strings.Cut(arg, "=")
		name, err := url.QueryUnescape(key)
		if err != nil {
			name = key
		}
		name = strings.ToLower(name)
		kind, _, _ := strings.Cut(name, ".")
		decoded, err := url.QueryUnescape(value)
		if err != nil {
			decoded = value
		}
		switch {
		case secretArgs[name], secretEnding.MatchString(name), smash && name == "e":
			arg = key + "=" + mark
		case magnet && magnetAddresses[kind]:
			arg = key + "=" + url.QueryEscape(HostOf(decoded))
		default:
			inner, rounds := nestedAddress(decoded)
			switch {
			case rounds > 0 && depth == maxNested:
				arg = key + "=" + mark
			case rounds > 0:
				if redacted := hide(inner, mark, signIn, depth+1); redacted != inner {
					for range rounds {
						redacted = url.QueryEscape(redacted)
					}
					arg = key + "=" + redacted
				}
			}
		}
		out.WriteString(arg + sep)
	}
	if hasFragment {
		out.WriteString("#" + fragment)
	}
	return out.String()
}

// nestedAddress unescapes an argument once escaped, as far as it was escaped
// again and at most three times more, and reports how many escapes it took to
// reach an address, or 0 when it holds none.
func nestedAddress(once string) (string, int) {
	s := once
	for rounds := 1; rounds <= 4; rounds++ {
		if strings.Contains(s, "://") || strings.HasPrefix(strings.ToLower(s), "magnet:") {
			return s, rounds
		}
		next, err := url.QueryUnescape(s)
		if err != nil || next == s {
			return "", 0
		}
		s = next
	}
	return "", 0
}

// addressInText finds an address in free text. It runs to the next blank,
// because a password in a sign-in may hold a quote or a bracket; RedactText
// gives back the punctuation a sentence puts after an address.
var addressInText = regexp.MustCompile(`(?i)\b(?:[a-z][a-z0-9+.-]*://|magnet:\?)\S+`)

// RedactText is s with RedactURL applied to every address in it, for a name,
// an error or a log line that may quote a link.
func RedactText(s string) string {
	if !strings.Contains(s, ":") {
		return s
	}
	return addressInText.ReplaceAllStringFunc(s, func(addr string) string {
		bare := strings.TrimRight(addr, `"'()<>[]{},.;:!?`)
		return RedactURL(bare) + addr[len(bare):]
	})
}

// HostsInText is s with every address in it cut to its server, for a log line
// about a download link that is itself the key to the file.
func HostsInText(s string) string {
	return addressInText.ReplaceAllStringFunc(s, func(addr string) string {
		bare := strings.TrimRight(addr, `"'()<>[]{},.;:!?`)
		return cmp.Or(HostOf(bare), "a link") + addr[len(bare):]
	})
}

// WithoutSignIn is s with the sign-in taken out of every address in it and
// nothing else changed, so a tracker's passkey stays where it is.
func WithoutSignIn(s string) string {
	if !strings.Contains(s, "@") {
		return s
	}
	return addressInText.ReplaceAllStringFunc(s, func(addr string) string {
		bare := strings.TrimRight(addr, `"'()<>[]{},.;:!?`)
		return userinfo.ReplaceAllString(bare, "$1") + addr[len(bare):]
	})
}

// RedactValues is a copy of m with RedactText applied to every value.
func RedactValues(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = RedactText(v)
	}
	return out
}

// HostOf is address s cut to its scheme and host, or empty when s is not an
// address with a host. It is all a tracker keeps, and all of an address that
// may carry a token in its path.
func HostOf(s string) string {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
