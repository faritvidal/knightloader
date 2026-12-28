package settings

import (
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/hostname"
)

// sanitizeAllowedHosts spells every name as the requests for it do, each once,
// and leaves out what is no host name.
func sanitizeAllowedHosts(n Settings) Settings {
	out := make([]string, 0, len(n.AllowedHosts))
	for _, typed := range n.AllowedHosts {
		if name, err := hostname.Clean(typed); err == nil && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	n.AllowedHosts = out
	return n
}
