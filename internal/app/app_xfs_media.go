package app

import (
	"context"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/engine"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
)

// mediaHandoff is the engine as the client of a video or picture site sees
// it. The file a player plays or a page shows goes to the engine under the
// page's name for it, with the page as its referer. An HLS stream goes to
// yt-dlp, which KnightLoader fetches every stream with. Pause, Resume and
// Remove follow the task to whichever took it.
type mediaHandoff struct {
	engineHandoff

	mu       sync.Mutex
	streamed map[string]bool
}

func newMediaHandoff(eng engineHandoff) *mediaHandoff {
	return &mediaHandoff{engineHandoff: eng, streamed: map[string]bool{}}
}

func (h *mediaHandoff) HandoverStream(taskID string, s xfs.Stream, conns int, relink func(context.Context) (xfs.Stream, error)) error {
	if s.HLS {
		yb := h.a.ytdlpStreams()
		if yb == nil {
			return xfs.ErrNoStreams
		}
		if _, err := h.a.checkHandover(taskID, s.URL); err != nil {
			return err
		}
		h.mark(taskID, true)
		yb.DownloadStream(taskID, ytdlp.Stream{URL: s.URL, Title: s.Title, ID: s.ID, Referer: s.Referer})
		return nil
	}
	h.mark(taskID, false)
	h.start(taskID, s.URL, referer(s), conns, func(j *engine.Job) {
		if j.Name == "" {
			j.Name = s.FileName()
		}
		j.RelinkHeaders = func(ctx context.Context) (string, map[string]string, error) {
			fresh, err := relink(ctx)
			return fresh.URL, referer(fresh), err
		}
	})
	return nil
}

func referer(s xfs.Stream) map[string]string {
	return map[string]string{"Referer": s.Referer}
}

func (h *mediaHandoff) mark(taskID string, streamed bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if streamed {
		h.streamed[taskID] = true
	} else {
		delete(h.streamed, taskID)
	}
}

// ytdlpFor is the yt-dlp backend when it took the task, nil when the engine
// did.
func (h *mediaHandoff) ytdlpFor(taskID string) *ytdlp.Backend {
	h.mu.Lock()
	streamed := h.streamed[taskID]
	h.mu.Unlock()
	if !streamed {
		return nil
	}
	h.a.bmu.RLock()
	defer h.a.bmu.RUnlock()
	return h.a.ytdlpRuns
}

func (h *mediaHandoff) Pause(taskID string) {
	if yb := h.ytdlpFor(taskID); yb != nil {
		yb.Pause(taskID)
		return
	}
	h.engineHandoff.Pause(taskID)
}

func (h *mediaHandoff) Resume(taskID string) {
	if yb := h.ytdlpFor(taskID); yb != nil {
		yb.Resume(taskID)
		return
	}
	h.engineHandoff.Resume(taskID)
}

func (h *mediaHandoff) Remove(taskID string, deleteFiles bool) {
	yb := h.ytdlpFor(taskID)
	h.mark(taskID, false)
	if yb != nil {
		yb.Remove(taskID, deleteFiles)
		return
	}
	h.engineHandoff.Remove(taskID, deleteFiles)
}

// ytdlpStreams is the yt-dlp backend while yt-dlp runs, nil otherwise.
func (a *App) ytdlpStreams() *ytdlp.Backend {
	a.bmu.RLock()
	defer a.bmu.RUnlock()
	if a.ytdlp == nil {
		return nil
	}
	return a.ytdlpRuns
}
