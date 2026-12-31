package app

import (
	"os"

	"github.com/junkerderprovinz/knightloader/internal/mediatools"
)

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
// at the next look.
func (a *App) applySystemPrograms() {
	on := a.SystemPrograms()
	if on == mediatools.SystemOnly() {
		return
	}
	mediatools.UseSystem(on)
	a.mediaToolsProber().Invalidate()
	a.rewireBackends()
	if !on && a.InstallMissingTools {
		a.spawn(a.autoUpdateMediaTools)
	}
}
