// Package silkfile is SilkFiles on the XFileSharing client. Its file page
// names the file without a size and holds the free button only. The page
// after it counts down and shows the script's own digits, or turns a free
// visitor away from a file over the free size cap.
package silkfile

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is SilkFiles.
var Site = &xfs.Site{
	ID:       "silkfile",
	Name:     "SilkFiles",
	Host:     "silkfile.com",
	OwnLogin: true,
}
