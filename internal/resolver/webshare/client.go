package webshare

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// The sign-in, the account fields and the codes FILE_LINK_FATAL_3 to 5 come
// from JDownloader's WebShareCz plugin, since they need an account or a
// locked file to be seen: the password is the SHA-1 of the MD5-crypt of the
// password under the salt /api/salt/ names, the digest an MD5 of the login,
// and the account tells VIP time in days, hours and minutes and credits in
// units of 10 MB. Everything else was seen live.

// DefaultSite is where the API answers.
const DefaultSite = "https://webshare.cz"

// maxBody caps how much of an answer is read. An answer is under a kilobyte.
const maxBody = 1 << 20

// creditUnit is the traffic one credit buys.
const creditUnit = 10 << 20

var (
	ErrNoLogin    = errors.New("webshare: no Webshare login is stored")
	ErrNotPremium = errors.New("webshare: the login has no VIP time or credits, so its downloads go out for free")
	// ErrPassword is a file locked with a password, which the client does
	// not send.
	ErrPassword = &hoster.Refusal{Reason: core.ReasonUnsupported, Msg: "webshare: the file is locked with a password, which KnightLoader's Webshare client does not send"}
	// ErrBusy is Webshare holding the file back for a while.
	ErrBusy = errors.New("webshare: Webshare says the file is unavailable for now")
	// errExpired is a token the API does not take.
	errExpired = errors.New("webshare: Webshare no longer takes the session")
)

// LoginError is Webshare turning the login down.
type LoginError = ownlogin.LoginError

// Account is what Webshare says about a login.
type Account = ownlogin.Account

// APIError is a refusal nothing else here explains, in Webshare's words.
type APIError struct {
	Code, Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("webshare: %s (%s)", e.Message, e.Code) }

// Client speaks to Webshare's API.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient asks site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

// answer is every field of the API's answers the client reads.
type answer struct {
	Status     string `xml:"status"`
	Code       string `xml:"code"`
	Message    string `xml:"message"`
	Name       string `xml:"name"`
	Size       int64  `xml:"size"`
	Available  string `xml:"available"`
	Removed    string `xml:"removed"`
	Password   string `xml:"password"`
	Link       string `xml:"link"`
	Salt       string `xml:"salt"`
	Token      string `xml:"token"`
	VIPDays    int64  `xml:"vip_days"`
	VIPHours   int64  `xml:"vip_hours"`
	VIPMinutes int64  `xml:"vip_minutes"`
	Credits    int64  `xml:"credits"`
}

// File is what file_info says about one file.
type File struct {
	Name string
	Size int64
}

// FileInfo reads what the API knows about the file id, which needs no
// login.
func (c *Client) FileInfo(ctx context.Context, id string) (File, error) {
	a, err := c.call(ctx, "file_info", url.Values{"ident": {id}, "wst": {""}})
	if err != nil {
		return File{}, err
	}
	if a.Removed == "1" || a.Available == "0" {
		return File{}, hoster.Gone("webshare")
	}
	return File{Name: strings.TrimSpace(a.Name), Size: a.Size}, nil
}

// Link asks for the download link of the file id, on the session token, ""
// for a free download.
func (c *Client) Link(ctx context.Context, id, token string) (string, error) {
	a, err := c.call(ctx, "file_link", url.Values{"ident": {id}, "wst": {token}})
	if err != nil {
		return "", err
	}
	if a.Link == "" {
		return "", errors.New("webshare: the file was answered without a link")
	}
	return a.Link, nil
}

// Login signs user in and reads the account, returning the session token
// the other calls go with.
func (c *Client) Login(ctx context.Context, user, password string) (string, Account, error) {
	a, err := c.call(ctx, "salt", url.Values{"username_or_email": {user}, "wst": {""}})
	if err != nil {
		return "", Account{}, err
	}
	sum := sha1.Sum([]byte(md5Crypt(password, a.Salt)))
	digest := md5.Sum([]byte(user + ":Webshare:" + password))
	a, err = c.call(ctx, "login", url.Values{
		"username_or_email": {user},
		"password":          {hex.EncodeToString(sum[:])},
		"digest":            {hex.EncodeToString(digest[:])},
		"keep_logged_in":    {"1"},
		"wst":               {""},
	})
	if err != nil {
		return "", Account{}, err
	}
	if a.Token == "" {
		return "", Account{}, errors.New("webshare: the sign-in was answered without a session")
	}
	acct, err := c.Account(ctx, a.Token)
	return a.Token, acct, err
}

// Account reads the account behind the session token.
func (c *Client) Account(ctx context.Context, token string) (Account, error) {
	a, err := c.call(ctx, "user_data", url.Values{"wst": {token}})
	if err != nil {
		return Account{}, err
	}
	vip := time.Duration(a.VIPDays)*24*time.Hour + time.Duration(a.VIPHours)*time.Hour + time.Duration(a.VIPMinutes)*time.Minute
	if vip > 0 {
		return Account{Premium: true, Expiry: time.Now().Add(vip).UTC()}, nil
	}
	left := a.Credits * creditUnit
	return Account{Premium: left > 0, TrafficLeft: left, TrafficKnown: true}, nil
}

// call posts a form to an API method, as the website does, and reads the
// answer. A refusal comes back as the error its code stands for.
func (c *Client) call(ctx context.Context, method string, form url.Values) (answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.site+"/api/"+method+"/", strings.NewReader(form.Encode()))
	if err != nil {
		return answer{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "text/xml")
	resp, err := c.hc.Do(req)
	if err != nil {
		return answer{}, fmt.Errorf("webshare: %s: %w", method, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return answer{}, fmt.Errorf("webshare: %s: %w", method, httpx.StripURL(err))
	}
	var a answer
	if err := xml.Unmarshal(raw, &a); err != nil {
		if resp.StatusCode != http.StatusOK {
			return answer{}, &APIError{Code: strconv.Itoa(resp.StatusCode), Message: http.StatusText(resp.StatusCode)}
		}
		return answer{}, fmt.Errorf("webshare: the answer to %s does not read: %w", method, err)
	}
	if a.Status != "OK" {
		return answer{}, classify(a.Code, a.Message)
	}
	return a, nil
}

// classify reads a refusal by its code.
func classify(code, message string) error {
	switch {
	case code == "FILE_INFO_FATAL_1", code == "FILE_LINK_FATAL_1":
		return hoster.Gone("webshare")
	case code == "FILE_INFO_FATAL_2", code == "FILE_LINK_FATAL_3":
		return ErrPassword
	case code == "FILE_LINK_FATAL_4":
		return ErrBusy
	case code == "FILE_LINK_FATAL_5":
		return &ownlogin.PauseError{Wait: 3 * time.Minute, Msg: "webshare: Webshare takes no more downloads at once from this account or address"}
	case code == "SALT_FATAL_1", strings.HasPrefix(code, "LOGIN_FATAL_"):
		return &LoginError{Msg: "webshare: Webshare turned the login down, so check the user name or email address and the password"}
	case strings.HasPrefix(code, "GET_USER_DATA_"):
		return errExpired
	}
	return &APIError{Code: code, Message: message}
}

// md5Crypt is the MD5-based crypt(3) of password under salt, as in
// "$1$salt$hash", which Webshare hashes the password of a sign-in with.
func md5Crypt(password, salt string) string {
	const magic = "$1$"
	salt = strings.TrimPrefix(salt, magic)
	if i := strings.IndexByte(salt, '$'); i >= 0 {
		salt = salt[:i]
	}
	if len(salt) > 8 {
		salt = salt[:8]
	}
	pw := []byte(password)
	alt := md5.Sum([]byte(password + salt + password))
	h := md5.New()
	h.Write([]byte(password + magic + salt))
	for n := len(pw); n > 0; n -= 16 {
		h.Write(alt[:min(n, 16)])
	}
	for n := len(pw); n > 0; n >>= 1 {
		if n&1 != 0 {
			h.Write([]byte{0})
		} else {
			h.Write(pw[:1])
		}
	}
	final := h.Sum(nil)
	for i := range 1000 {
		h := md5.New()
		if i&1 != 0 {
			h.Write(pw)
		} else {
			h.Write(final)
		}
		if i%3 != 0 {
			h.Write([]byte(salt))
		}
		if i%7 != 0 {
			h.Write(pw)
		}
		if i&1 != 0 {
			h.Write(final)
		} else {
			h.Write(pw)
		}
		final = h.Sum(nil)
	}
	const itoa64 = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	var out strings.Builder
	out.WriteString(magic + salt + "$")
	put := func(v uint32, n int) {
		for ; n > 0; n-- {
			out.WriteByte(itoa64[v&0x3f])
			v >>= 6
		}
	}
	for _, g := range [][3]int{{0, 6, 12}, {1, 7, 13}, {2, 8, 14}, {3, 9, 15}, {4, 10, 5}} {
		put(uint32(final[g[0]])<<16|uint32(final[g[1]])<<8|uint32(final[g[2]]), 4)
	}
	put(uint32(final[11]), 2)
	return out.String()
}
