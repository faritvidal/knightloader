package settings

// The event programs (Settings.EventPrograms): what this instance starts when
// something happens. The sibling of settings_notify.go, which sends a message
// on the same events instead of starting a program.

import (
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/eventprog"
)

// sanitizeEventPrograms hands the list to the package that runs it, so what a
// row may contain is written down once, next to the code that starts it.
//
// Older versions had one switch over all programs and kept it in ModulesOff.
// Off there means off for each of them.
func sanitizeEventPrograms(n Settings) Settings {
	n.EventPrograms = eventprog.Sanitize(n.EventPrograms)
	if n.ModuleOff("eventprograms") {
		for i := range n.EventPrograms {
			n.EventPrograms[i].Enabled = false
		}
		n.ModulesOff = slices.DeleteFunc(slices.Clone(n.ModulesOff), func(id string) bool { return id == "eventprograms" })
	}
	return n
}
