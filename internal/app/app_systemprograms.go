package app

import (
	"log"
	"os"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/mediatools"
)

// ownProgramsEvery is how often the app's own programs, once out of use, look
// whether the last video download that started with them is done.
var ownProgramsEvery = 5 * time.Second

// SystemPrograms reports whether yt-dlp, ffmpeg, Deno and UnRAR come from the
// system: as chosen in the settings, else as KL_SYSTEM_PROGRAMS says, which a
// distribution's package sets so that it counts from the first start.
func (a *App) SystemPrograms() bool {
	if on := a.Settings.Get().SystemPrograms; on != nil {
		return *on
	}
	return os.Getenv("KL_SYSTEM_PROGRAMS") == "1"
}

// applySystemPrograms switches the running app between the system's programs
// and its own. Back on its own, it fetches what is missing at once instead of
// at the next look, and off them it deletes them.
func (a *App) applySystemPrograms() {
	on := a.SystemPrograms()
	if on == mediatools.SystemOnly() {
		return
	}
	mediatools.UseSystem(on)
	a.mediaToolsProber().Invalidate()
	a.rewireBackends()
	switch {
	case on:
		a.spawn(a.removeOwnPrograms)
	case a.InstallMissingTools:
		a.spawn(a.autoUpdateMediaTools)
	}
}

// removeOwnPrograms deletes the fetched yt-dlp, ffmpeg and Deno while the
// system's are in use. It waits for the video downloads under way, since those
// keep to the programs they started with.
func (a *App) removeOwnPrograms() {
	tick := time.NewTicker(ownProgramsEvery)
	defer tick.Stop()
	for a.SystemPrograms() && a.downloadsVideo() {
		select {
		case <-tick.C:
		case <-a.ctx.Done():
			return
		}
	}
	for _, p := range []struct {
		name   string
		mu     *sync.Mutex
		remove func(dataDir string) error
	}{
		{"yt-dlp", &a.ytdlpMu, mediatools.RemoveYtdlp},
		{"ffmpeg", &a.ffmpegMu, mediatools.RemoveFFmpeg},
		{"deno", &a.denoMu, mediatools.RemoveDeno},
	} {
		p.mu.Lock()
		if a.SystemPrograms() {
			if err := p.remove(a.DataDir); err != nil {
				log.Printf("%s: the fetched copy is not needed any more but could not be deleted: %v", p.name, err)
			}
		}
		p.mu.Unlock()
	}
}

func (a *App) downloadsVideo() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, on := range a.active {
		if t := a.tasks[id]; on && t != nil && t.Resolver == "ytdlp" {
			return true
		}
	}
	return false
}
