package yandexdisk

import (
	"context"
	"encoding/json"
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
)

// DefaultAPI is where Yandex's Disk API answers.
const DefaultAPI = "https://cloud-api.yandex.net"

// maxAnswer caps how much of an answer is read. A page of a folder with
// pageSize items is some 300 KB.
const maxAnswer = 4 << 20

// pageSize is how many items of a folder one request asks for.
const pageSize = 200

// limitWait is how long a file waits whose public downloads Yandex has
// stopped for the day.
const limitWait = time.Hour

// Client asks Yandex's public Disk API about shares.
type Client struct {
	hc   *http.Client
	api  string
	page int
}

// NewClient talks to api, DefaultAPI outside tests, through hc.
func NewClient(api string, hc *http.Client) *Client {
	return &Client{hc: hc, api: strings.TrimSuffix(api, "/"), page: pageSize}
}

// resource is the part of a public resource the client reads. A folder lists
// one page of its items, each with its path inside the share.
type resource struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Embedded struct {
		Items  []resource `json:"items"`
		Offset int        `json:"offset"`
		Total  int        `json:"total"`
	} `json:"_embedded"`
}

// apiError is how the API turns a request down.
type apiError struct {
	Status      int    `json:"-"`
	Name        string `json:"error"`
	Description string `json:"description"`
}

func (e *apiError) Error() string {
	if e.Description != "" {
		return "yandex disk: " + e.Description
	}
	return fmt.Sprintf("yandex disk: the API answered %d", e.Status)
}

// query is the share and the item of l as the API takes them.
func query(l link) url.Values {
	q := url.Values{"public_key": {l.share()}}
	if l.item != "" {
		q.Set("path", l.item)
	}
	return q
}

// resource reads what l points at, a folder's items from offset on.
func (c *Client) resource(ctx context.Context, l link, offset int) (resource, error) {
	q := query(l)
	q.Set("limit", strconv.Itoa(c.page))
	if offset > 0 {
		q.Set("offset", strconv.Itoa(offset))
	}
	var r resource
	err := c.get(ctx, "/v1/disk/public/resources", q, &r)
	return r, refusal(err)
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("yandex disk: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("yandex disk: %w", httpx.StripURL(err))
	}
	if resp.StatusCode != http.StatusOK {
		e := &apiError{Status: resp.StatusCode}
		json.Unmarshal(body, e)
		return e
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("yandex disk: the API answered in a shape it does not use: %w", err)
	}
	return nil
}

// refusal turns the API's reasons into the ones a task fails or waits with,
// and leaves any other error as it is.
func refusal(err error) error {
	var e *apiError
	if !errors.As(err, &e) {
		return err
	}
	switch {
	case e.Status == http.StatusNotFound || e.Name == "DiskNotFoundError":
		return hoster.Gone("yandex disk")
	case e.Status == http.StatusTooManyRequests || strings.Contains(e.Name, "LimitExceeded"):
		return &hoster.WaitError{Wait: limitWait, Why: "Yandex stopped the public downloads of this file for now", Reason: core.ReasonLimit}
	}
	return err
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock asks for the file and then for the address it downloads from. A
// folder is opened into its files when it is added, so it cannot come here
// as one download.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	l, ok := parse(raw)
	if !ok {
		return hoster.Link{}, fmt.Errorf("yandex disk: %s is not a link to a share", raw)
	}
	r, err := c.resource(ctx, l, 0)
	if err != nil {
		return hoster.Link{}, err
	}
	if r.Type == "dir" {
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonUnsupported, Msg: "yandex disk: a folder link opens into its files when it is added, and cannot be downloaded as one"}
	}
	var dl struct {
		Href string `json:"href"`
	}
	if err := c.get(ctx, "/v1/disk/public/resources/download", query(l), &dl); err != nil {
		return hoster.Link{}, refusal(err)
	}
	if dl.Href == "" {
		return hoster.Link{}, fmt.Errorf("yandex disk: the API named no address for %s", r.Name)
	}
	return hoster.Link{URL: dl.Href, Name: r.Name, Size: r.Size}, nil
}
