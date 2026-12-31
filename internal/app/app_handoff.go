package app

// The engine as the backends that resolve a link and pass the transfer on see
// it: a debrid service or TorBox after its unlock, the clients for 1fichier,
// Pixeldrain, Gofile, Mediafire, Krakenfiles, Workupload and the cloud shares
// once the hoster hands out a link, a Usenet service that fetched an NZB, and
// the user's own servers for a WebDAV address. The file goes where the task's
// folder rules put it, through the working folder and under the collision
// policy, and over the route, as a direct download's does.
// Handed the engine as it is, they would write into its own folder, whatever
// the category or package says, and go out over the machine's own connection
// whatever the VPN switches say.

import (
	"context"
	"errors"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/engine"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

type engineHandoff struct {
	*engine.Engine
	a *App
}

// Download is the WebDAV handover, whose login travels as headers.
func (h engineHandoff) Download(taskID, url string, headers map[string]string, conns int) {
	h.start(taskID, url, headers, conns, nil)
}

// Handover is a debrid service's or TorBox's, with its way back to a fresh
// link (see engine.Job.Relink).
func (h engineHandoff) Handover(taskID, url string, conns int, relink func(context.Context) (string, error)) {
	h.start(taskID, url, nil, conns, func(j *engine.Job) { j.Relink = relink })
}

// HandoverHeaders is Handover for a hoster whose download servers want
// headers of their own, such as Gofile's account token cookie. A fresh link
// brings its own (see engine.Job.RelinkHeaders).
func (h engineHandoff) HandoverHeaders(taskID, url string, headers map[string]string, conns int, relink func(context.Context) (string, map[string]string, error)) {
	h.start(taskID, url, headers, conns, func(j *engine.Job) { j.RelinkHeaders = relink })
}

// HandoverOnce is Handover for a link that answers a single request, such as
// a free 1fichier download's (see engine.Job.Once).
func (h engineHandoff) HandoverOnce(taskID, url string, relink func(context.Context) (string, error)) {
	h.start(taskID, url, nil, 1, func(j *engine.Job) { j.Relink, j.Once = relink, true })
}

// start starts the transfer, unless the task was removed while its link was
// being unlocked. set adds what only this kind of handover carries. A folder a
// package rename is moving is waited for, so the transfer starts in the new
// one.
func (h engineHandoff) start(taskID, url string, headers map[string]string, conns int, set func(*engine.Job)) {
	within, err := h.a.checkHandover(taskID, url)
	if err != nil {
		h.a.onUpdate(taskID, core.Update{Status: core.StatusError, Err: err.Error()})
		return
	}
	h.a.mu.Lock()
	h.a.awaitRelocationLocked(taskID)
	job, err := h.a.handedJobLocked(h.a.ctx, taskID, url, headers, conns)
	if err != nil {
		h.a.mu.Unlock()
		var unusable *unusableConnection
		if errors.As(err, &unusable) {
			unusable.log(taskID)
			h.a.onUpdate(taskID, core.Update{
				Status: core.StatusError, Err: unusable.Error(),
				Code: core.CodeConnectionUnusable, Params: unusable.params(),
			})
		}
		return
	}
	h.a.beginHandoverLocked(taskID)
	h.a.mu.Unlock()
	defer h.a.endHandover(taskID)
	job.Within = within
	if set != nil {
		set(&job)
	}
	h.a.checkRelinks(&job, taskID)
	h.Engine.Start(job)
}

// HandoverAnywhere lets tests hand over the address of a server of their own
// on 127.0.0.1.
var HandoverAnywhere atomic.Bool

// checkHandover returns why a transfer for the task may not go to address, or
// else how far inside the network it may lead: a hoster names its download
// server itself, and must not name one further inside than the link the task
// was added for.
func (a *App) checkHandover(taskID, address string) (*httpx.Scope, error) {
	if HandoverAnywhere.Load() {
		return nil, nil
	}
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, errors.New("the download address the service gave is not a web address")
	}
	a.mu.Lock()
	t := a.tasks[taskID]
	if t == nil {
		a.mu.Unlock()
		return nil, nil
	}
	link, within, class := t.URL, reachLimit(t), vpnClasses[trafficOf(t)]
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	limit := httpx.ScopePublic
	if within != nil {
		limit = *within
	} else if l, err := url.Parse(link); err == nil && l.Hostname() != "" {
		limit = httpx.LimitOfHostFor(ctx, class, l.Hostname())
	}
	if httpx.ScopeOfHostFor(ctx, class, u.Hostname()) > limit {
		return nil, errors.New("the download address the service gave leads into the home network")
	}
	return &limit, nil
}

// checkRelinks holds the fresh links job asks for to what checkHandover allows
// its first one.
func (a *App) checkRelinks(job *engine.Job, taskID string) {
	if relink := job.Relink; relink != nil {
		job.Relink = func(ctx context.Context) (string, error) {
			fresh, err := relink(ctx)
			if err == nil {
				_, err = a.checkHandover(taskID, fresh)
			}
			return fresh, err
		}
	}
	if relink := job.RelinkHeaders; relink != nil {
		job.RelinkHeaders = func(ctx context.Context) (string, map[string]string, error) {
			fresh, headers, err := relink(ctx)
			if err == nil {
				_, err = a.checkHandover(taskID, fresh)
			}
			return fresh, headers, err
		}
	}
}

// connectionRecheck is how often a handed-over link waiting for a busy
// connection asks again.
const connectionRecheck = time.Second

// handedJobLocked is engineJobLocked for a link a backend handed over to the
// task taskID, on the route a direct download of it would take. The picker
// sees the host that serves the file, not the one the task was added for.
//
// While every connection that may carry that host is busy, it gives up a.mu,
// waits and asks again, since going out over the machine's own address would
// bypass the proxy the user chose. It gives up with an error once the task is
// removed or stopped, once ctx ends, or when the connection is one no
// download can use. Caller holds a.mu, and holds it again on return.
func (a *App) handedJobLocked(ctx context.Context, taskID, url string, headers map[string]string, conns int) (engine.Job, error) {
	for waited := false; ; waited = true {
		t := a.tasks[taskID]
		if t == nil {
			return engine.Job{}, errors.New("the download was removed")
		}
		// The user stopping the download ends the wait.
		if waited && !a.active[taskID] {
			return engine.Job{}, errors.New("the download was stopped while it waited for a connection")
		}
		route, chosen, err := a.routeForLocked(t, hostOf(url))
		if err == nil {
			job := a.engineJobLocked(t, a.Settings.Get(), url, headers, conns)
			job.Route, t.Connection = route, chosen
			return job, nil
		}
		if !errors.Is(err, errConnectionBusy) {
			return engine.Job{}, err
		}
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			a.mu.Lock()
			return engine.Job{}, ctx.Err()
		case <-time.After(connectionRecheck):
		}
		a.mu.Lock()
		a.awaitRelocationLocked(taskID)
	}
}
