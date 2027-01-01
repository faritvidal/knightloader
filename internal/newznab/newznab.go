// Package newznab searches Usenet indexers through the Newznab API and fetches
// the .nzb of a result. A result's link carries the indexer's API key, so it
// stays on the server: clients get an opaque id, and Hits turns it back into
// the result for a short while.
package newznab

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/usenet"
)

// Indexer is one Newznab endpoint and its API key.
type Indexer struct {
	ID     string
	Name   string
	URL    string
	APIKey string
}

// Mode picks the Newznab search function.
type Mode string

const (
	ModeAny   Mode = ""
	ModeTV    Mode = "tv"
	ModeMovie Mode = "movie"
)

// Query is one search: the text, the mode and the Newznab category numbers.
type Query struct {
	Text       string
	Mode       Mode
	Categories []int
}

// Result is one release an indexer listed.
type Result struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Indexer   string    `json:"indexer"`
	IndexerID string    `json:"indexerId"`
	Size      int64     `json:"size"`
	Published time.Time `json:"published,omitzero"`
	// Grabs is nil where the indexer does not count them.
	Grabs *int `json:"grabs,omitempty"`
	link  string
}

// Link is where the result's .nzb is fetched, API key and all.
func (r Result) Link() string { return r.link }

// The ways a call to an indexer fails, as Error.Code names them.
const (
	CodeUnreachable = "unreachable"
	CodeTimeout     = "timeout"
	CodeRefused     = "refused"
	CodeStatus      = "status"
	CodeNotNewznab  = "notNewznab"
	CodeNotNZB      = "notNzb"
)

// Error is a failed call to an indexer. Detail is the indexer's own reason, an
// HTTP status or a network error, and never the request's address.
type Error struct {
	Indexer string
	Code    string
	Detail  string
}

func (e *Error) Error() string {
	switch e.Code {
	case CodeUnreachable:
		return fmt.Sprintf("%s could not be reached: %s", e.Indexer, e.Detail)
	case CodeTimeout:
		return e.Indexer + " did not answer in time"
	case CodeRefused:
		return fmt.Sprintf("%s refused the request: %s", e.Indexer, e.Detail)
	case CodeStatus:
		return fmt.Sprintf("%s answered with %s", e.Indexer, e.Detail)
	case CodeNotNZB:
		return e.Indexer + " sent something that is not an .nzb file"
	}
	return e.Indexer + " did not answer like a Newznab indexer"
}

// Failure is an indexer a search could not ask, as a client shows it.
type Failure struct {
	Indexer string `json:"indexer"`
	Code    string `json:"code"`
	Detail  string `json:"detail,omitempty"`
}

// Client asks one indexer.
type Client struct {
	ix   Indexer
	http *http.Client
}

// New is a client for ix. A nil hc gets a client with a minute's ceiling, which
// the caller's context usually cuts shorter.
func New(ix Indexer, hc *http.Client) *Client {
	if hc == nil {
		hc = httpx.New(httpx.Options{Timeout: time.Minute})
	}
	return &Client{ix: ix, http: hc}
}

// maxResults is how many results of one answer are taken. Indexers send a
// hundred at a time.
const maxResults = 1000

// Search asks the indexer for q.
func (c *Client) Search(ctx context.Context, q Query) ([]Result, error) {
	params := url.Values{"t": {"search"}, "q": {q.Text}, "extended": {"1"}}
	switch q.Mode {
	case ModeTV:
		params.Set("t", "tvsearch")
	case ModeMovie:
		params.Set("t", "movie")
	}
	if len(q.Categories) > 0 {
		cats := make([]string, len(q.Categories))
		for i, n := range q.Categories {
			cats[i] = strconv.Itoa(n)
		}
		params.Set("cat", strings.Join(cats, ","))
	}
	body, err := c.get(ctx, params)
	if err != nil {
		return nil, err
	}
	var feed struct {
		XMLName xml.Name `xml:"rss"`
		Items   []struct {
			Title     string `xml:"title"`
			Link      string `xml:"link"`
			PubDate   string `xml:"pubDate"`
			Enclosure struct {
				URL    string `xml:"url,attr"`
				Length int64  `xml:"length,attr"`
			} `xml:"enclosure"`
			Attrs []struct {
				Name  string `xml:"name,attr"`
				Value string `xml:"value,attr"`
			} `xml:"attr"`
		} `xml:"channel>item"`
	}
	if xml.Unmarshal(body, &feed) != nil {
		return nil, c.fail(CodeNotNewznab, "")
	}
	out := make([]Result, 0, len(feed.Items))
	for _, it := range feed.Items[:min(len(feed.Items), maxResults)] {
		r := Result{Title: strings.TrimSpace(it.Title), Indexer: c.ix.Name, IndexerID: c.ix.ID, link: it.Enclosure.URL, Size: it.Enclosure.Length}
		if r.link == "" {
			r.link = strings.TrimSpace(it.Link)
		}
		r.Published = parseDate(it.PubDate)
		for _, a := range it.Attrs {
			switch a.Name {
			case "size":
				if n, err := strconv.ParseInt(a.Value, 10, 64); err == nil {
					r.Size = n
				}
			case "grabs":
				if n, err := strconv.Atoi(a.Value); err == nil {
					r.Grabs = &n
				}
			case "usenetdate":
				if t := parseDate(a.Value); !t.IsZero() {
					r.Published = t
				}
			}
		}
		if r.Title == "" || r.link == "" {
			continue
		}
		sum := sha256.Sum256([]byte(c.ix.ID + "\n" + r.link))
		r.ID = hex.EncodeToString(sum[:12])
		out = append(out, r)
	}
	return out, nil
}

var dateLayouts = []string{time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700", time.RFC3339}

func parseDate(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// Caps asks the indexer what it can do, which tests the address and the key
// with one call.
func (c *Client) Caps(ctx context.Context) error {
	body, err := c.get(ctx, url.Values{"t": {"caps"}})
	if err != nil {
		return err
	}
	var caps struct {
		XMLName xml.Name `xml:"caps"`
	}
	if xml.Unmarshal(body, &caps) != nil {
		return c.fail(CodeNotNewznab, "")
	}
	return nil
}

// FetchNZB fetches the .nzb a result links to.
func (c *Client) FetchNZB(ctx context.Context, link string) ([]byte, error) {
	body, err := c.do(ctx, link, usenet.MaxNZBBytes)
	if err != nil {
		return nil, err
	}
	if !usenet.IsNZB(body) {
		if e := refusal(body); e != "" {
			return nil, c.fail(CodeRefused, e)
		}
		return nil, c.fail(CodeNotNZB, "")
	}
	return body, nil
}

// apiURL is the indexer's address with /api added where it lacks it, as
// Sonarr's form keeps the API path in a field of its own.
func (c *Client) apiURL() (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(c.ix.URL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, c.fail(CodeUnreachable, "the address is not an http or https address")
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/api") {
		u.Path += "/api"
	}
	return u, nil
}

func (c *Client) get(ctx context.Context, params url.Values) ([]byte, error) {
	u, err := c.apiURL()
	if err != nil {
		return nil, err
	}
	q := u.Query()
	for k, v := range params {
		q[k] = v
	}
	if c.ix.APIKey != "" {
		q.Set("apikey", c.ix.APIKey)
	}
	u.RawQuery = q.Encode()
	body, err := c.do(ctx, u.String(), 16<<20)
	if err != nil {
		return nil, err
	}
	if e := refusal(body); e != "" {
		return nil, c.fail(CodeRefused, e)
	}
	return body, nil
}

// do fetches addr and returns at most limit bytes of the body. Every error
// leaves the address out, since it carries the key. The indexer picks its
// redirects and result links, so none of them may lead further inside the
// network than the indexer itself.
func (c *Client) do(ctx context.Context, addr string, limit int64) ([]byte, error) {
	ix, err := c.apiURL()
	if err != nil {
		return nil, err
	}
	ctx = httpx.Confine(ctx, httpx.LimitOfHost(ctx, ix.Hostname()))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, c.fail(CodeUnreachable, "the address is not valid")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, c.fail(CodeTimeout, "")
		}
		return nil, c.fail(CodeUnreachable, httpx.StripURL(err).Error())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, c.fail(CodeTimeout, "")
		}
		return nil, c.fail(CodeUnreachable, httpx.StripURL(err).Error())
	}
	if resp.StatusCode != http.StatusOK {
		if e := refusal(body); e != "" {
			return nil, c.fail(CodeRefused, e)
		}
		return nil, c.fail(CodeStatus, resp.Status)
	}
	if int64(len(body)) > limit {
		return nil, c.fail(CodeNotNZB, "")
	}
	return body, nil
}

// refusal is the description of a Newznab error document, or "".
func refusal(body []byte) string {
	var e struct {
		XMLName     xml.Name `xml:"error"`
		Code        string   `xml:"code,attr"`
		Description string   `xml:"description,attr"`
	}
	if xml.Unmarshal(body, &e) != nil {
		return ""
	}
	return cmp.Or(strings.TrimSpace(e.Description), "error "+e.Code)
}

// fail leaves the key out of detail, where an indexer may have quoted the
// request back.
func (c *Client) fail(code, detail string) *Error {
	if key := c.ix.APIKey; key != "" {
		detail = strings.NewReplacer(key, "redacted", url.QueryEscape(key), "redacted").Replace(detail)
	}
	return &Error{Indexer: c.ix.Name, Code: code, Detail: detail}
}

// SearchAll asks every client at once, each for at most each, and merges what
// they found, newest first. An indexer that fails is listed in the failures
// and leaves the others' results alone.
func SearchAll(ctx context.Context, clients []*Client, q Query, each time.Duration) ([]Result, []Failure) {
	type answer struct {
		results []Result
		err     error
	}
	answers := make([]answer, len(clients))
	var wg sync.WaitGroup
	for i, c := range clients {
		wg.Go(func() {
			cctx, cancel := context.WithTimeout(ctx, each)
			defer cancel()
			rs, err := c.Search(cctx, q)
			answers[i] = answer{rs, err}
		})
	}
	wg.Wait()
	results := []Result{}
	failures := []Failure{}
	for i, a := range answers {
		if a.err != nil {
			f := Failure{Indexer: clients[i].ix.Name, Code: CodeUnreachable, Detail: a.err.Error()}
			var e *Error
			if errors.As(a.err, &e) {
				f.Code, f.Detail = e.Code, e.Detail
			}
			failures = append(failures, f)
			continue
		}
		results = append(results, a.results...)
	}
	slices.SortStableFunc(results, func(a, b Result) int {
		return cmp.Or(b.Published.Compare(a.Published), strings.Compare(a.Title, b.Title))
	})
	return results, failures
}

// Hits remembers the results of recent searches by id, so a client can name
// one to add without ever holding its link.
type Hits struct {
	mu    sync.Mutex
	ttl   time.Duration
	max   int
	byID  map[string]hit
	order []string
	now   func() time.Time
}

type hit struct {
	r  Result
	at time.Time
}

// NewHits keeps each result for ttl and at most max of them.
func NewHits(ttl time.Duration, max int) *Hits {
	return &Hits{ttl: ttl, max: max, byID: map[string]hit{}, now: time.Now}
}

// Remember stores rs, a result found again moving to the back of the line.
func (h *Hits) Remember(rs []Result) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	for _, r := range rs {
		if _, ok := h.byID[r.ID]; ok {
			h.order = slices.DeleteFunc(h.order, func(id string) bool { return id == r.ID })
		}
		h.byID[r.ID] = hit{r, now}
		h.order = append(h.order, r.ID)
		if len(h.order) > h.max {
			delete(h.byID, h.order[0])
			h.order = h.order[1:]
		}
	}
}

// Find returns the result remembered under id, unless it is older than the
// time results are kept.
func (h *Hits) Find(id string) (Result, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	x, ok := h.byID[id]
	if !ok || h.now().Sub(x.at) > h.ttl {
		return Result{}, false
	}
	return x.r, true
}
