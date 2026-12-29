//go:build !windows

package webmark

// Set does nothing outside Windows.
func Set(string) {}

// Has is false outside Windows.
func Has(string) bool { return false }
