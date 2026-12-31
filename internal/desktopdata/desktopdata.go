// Package desktopdata is where the desktop app keeps its data.
package desktopdata

import (
	"os"
	"path/filepath"
)

// Dir is the data folder of the desktop app named product: KL_DATA when it is
// set, else product under the user's config folder.
func Dir(product string) string {
	if v := os.Getenv("KL_DATA"); v != "" {
		return v
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, product)
	}
	return "kl-data"
}
