package update

import "os"

// Packaged reports whether the program came with a Linux package, whose
// launcher sets KL_PACKAGED=1. The package manager then owns its files.
func Packaged() bool { return os.Getenv("KL_PACKAGED") == "1" }
