package debrid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// StoragePortal speaks Storage Portal's external API v1 with the API key as a
// bearer token. Its documentation page renders in the browser only, so the
// paths, fields and status codes follow JDownloader's StoragePortalCom.java
// and the answers the live API gives.
type StoragePortal struct {
	key  string
	base string
	hc   *http.Client
	// maxPoll caps the wait between two looks at a file Storage Portal is
	// still fetching.
	maxPoll time.Duration

	capMu     sync.Mutex
	chunkCaps map[string]int
}

// NewStoragePortal takes the API key from https://www.storage-portal.com/profile,
// which starts with obb_.
func NewStoragePortal(key string) *StoragePortal {
	return &StoragePortal{
		key:       key,
		base:      "https://www.storage-portal.com/api/external/v1",
		hc:        httpx.New(httpx.Options{Class: httpx.ClassDebrid, Internet: true, Timeout: 60 * time.Second}),
		maxPoll:   time.Minute,
		chunkCaps: map[string]int{},
	}
}

func (*StoragePortal) ID() string    { return "storageportal" }
func (*StoragePortal) Label() string { return "Storage Portal" }

// storageportalRefusal is an answer with success false.
type storageportalRefusal struct {
	path   string
	status int64
	msg    string
}

func (e *storageportalRefusal) Error() string {
	var why string
	switch e.status {
	case 1:
		why = "the API key was refused"
	case 2, 52, 55, 56:
		why = "the account cannot download right now"
	case 54:
		why = "the limit for this hoster is used up"
	case 102, 103:
		why = "Storage Portal cannot download this link"
	case 104:
		why = "the file is offline or the hoster gave no information about it"
	case 109, 110:
		why = "the file is password protected"
	default:
		why = fmt.Sprintf("refused with status %d", e.status)
	}
	if e.msg != "" {
		why += " (" + e.msg + ")"
	}
	return "storageportal " + e.path + ": " + why
}

// call sends one request and decodes the data of a successful answer into out.
func (s *StoragePortal) call(ctx context.Context, method, path string, body any, out any) error {
	if s.key == "" {
		return errors.New("storageportal: an API key is required")
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.base+path, rd)
	if err != nil {
		return fmt.Errorf("storageportal %s: %w", path, httpx.StripURL(err))
	}
	req.Header.Set("Authorization", "Bearer "+s.key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return fmt.Errorf("storageportal %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("storageportal %s: %w", path, err)
	}
	var env struct {
		Success bool            `json:"success"`
		Status  json.RawMessage `json:"status"`
		Msg     string          `json:"msg"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return fmt.Errorf("storageportal %s: unreadable answer (%s)", path, resp.Status)
	}
	if !env.Success {
		return &storageportalRefusal{path: path, status: looseInt(env.Status), msg: strings.TrimSpace(env.Msg)}
	}
	if json.Unmarshal(env.Data, out) != nil {
		return fmt.Errorf("storageportal %s: unreadable answer", path)
	}
	return nil
}

// storageportalAccount is the data of /account.
type storageportalAccount struct {
	AccountType string          `json:"accountType"`
	TrafficMax  json.RawMessage `json:"trafficmax"`
	TrafficLeft json.RawMessage `json:"trafficleft"`
}

// Authenticate checks the key against /account.
func (s *StoragePortal) Authenticate(ctx context.Context) error {
	var got storageportalAccount
	return s.call(ctx, http.MethodGet, "/account", nil, &got)
}

// Hosts reads /hosts/grouped, where each hoster lists all of its domains. A
// hoster that is not working or has no traffic left today is left out.
func (s *StoragePortal) Hosts(ctx context.Context) (map[string]bool, error) {
	var got struct {
		Hosts []struct {
			Domains     []string        `json:"domains"`
			Working     bool            `json:"currently_working"`
			MaxChunks   json.RawMessage `json:"maxChunks"`
			Resumable   bool            `json:"resumable"`
			TrafficLeft json.RawMessage `json:"trafficleft"`
		} `json:"supportedhosts"`
	}
	if err := s.call(ctx, http.MethodGet, "/hosts/grouped", nil, &got); err != nil {
		return nil, err
	}
	set := map[string]bool{}
	caps := map[string]int{}
	for _, h := range got.Hosts {
		if left, sized := mydebridBytes(h.TrafficLeft); !h.Working || (sized && left <= 0) {
			continue
		}
		chunks := int(looseInt(h.MaxChunks))
		if !h.Resumable {
			chunks = 1
		}
		for _, name := range h.Domains {
			d := NormalizeHost(name)
			if d == "" || !strings.Contains(d, ".") {
				continue
			}
			set[d] = true
			if chunks > 0 {
				caps[d] = chunks
			}
		}
	}
	if len(set) == 0 {
		return nil, errors.New("storageportal /hosts/grouped: named no working hosts")
	}
	s.capMu.Lock()
	s.chunkCaps = caps
	s.capMu.Unlock()
	return set, nil
}

// HostLimit satisfies HostLimiter with the hoster's maxChunks, and 0 for a
// host the list has not been read for.
func (s *StoragePortal) HostLimit(host string) int {
	s.capMu.Lock()
	defer s.capMu.Unlock()
	return s.chunkCaps[NormalizeHost(host)]
}

// storageportalLink is the data of /unrestrict and of /link/{id}.
type storageportalLink struct {
	LinkID       json.RawMessage `json:"linkId"`
	Ready        bool            `json:"download_ready"`
	Link         string          `json:"link"`
	RemoteStatus string          `json:"remote_status"`
	PollAfter    json.RawMessage `json:"poll_after_seconds"`
}

// Unlock posts the link to /unrestrict. A file Storage Portal has to fetch
// to its own servers first is polled at /link/{id} until it is ready, at the
// pace the answers ask for.
func (s *StoragePortal) Unlock(ctx context.Context, link string) (Direct, error) {
	var got storageportalLink
	if err := s.call(ctx, http.MethodPost, "/unrestrict", map[string]string{"url": link}, &got); err != nil {
		return Direct{}, err
	}
	id := megadebridString(got.LinkID)
	for !got.Ready {
		if strings.EqualFold(got.RemoteStatus, "error") {
			return Direct{}, errors.New("storageportal: fetching the file to Storage Portal failed")
		}
		if id == "" {
			return Direct{}, errors.New("storageportal /unrestrict: the file is not ready and the answer named no link id")
		}
		wait := min(time.Duration(max(looseInt(got.PollAfter), 1))*time.Second, s.maxPoll)
		select {
		case <-ctx.Done():
			return Direct{}, fmt.Errorf("storageportal: the file is still on its way to Storage Portal: %w", ctx.Err())
		case <-time.After(wait):
		}
		got = storageportalLink{}
		if err := s.call(ctx, http.MethodGet, "/link/"+url.PathEscape(id), nil, &got); err != nil {
			return Direct{}, err
		}
	}
	if !strings.HasPrefix(got.Link, "http") {
		return Direct{}, errors.New("storageportal: no direct link returned")
	}
	return Direct{URL: got.Link}, nil
}

// Account reads /account. Storage Portal sells traffic without an end date,
// so a premium account reports its traffic and no expiry.
func (s *StoragePortal) Account(ctx context.Context) (AccountInfo, error) {
	var got storageportalAccount
	if err := s.call(ctx, http.MethodGet, "/account", nil, &got); err != nil {
		return AccountInfo{}, err
	}
	if !strings.EqualFold(got.AccountType, "premium") {
		return AccountInfo{Tier: "free"}, nil
	}
	info := AccountInfo{Tier: "premium"}
	if limit := looseInt(got.TrafficMax); limit > 0 {
		info.Traffic.LimitBytes = limit
		info.Traffic.UsedBytes = max(limit-looseInt(got.TrafficLeft), 0)
	}
	return info, nil
}
