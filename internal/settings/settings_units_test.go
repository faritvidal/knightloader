package settings

import "testing"

// The settings page shows and takes these figures in steps of 1024, so a box
// that says 0.5 GB has to mean that many bytes here too.
func TestSizesTypedInGBCountInStepsOf1024(t *testing.T) {
	if DefaultDiskReserve != 512<<20 {
		t.Errorf("the reserve ships at %d bytes, want the 0.5 GB the page shows", DefaultDiskReserve)
	}
	if maxDiskBytes != 1<<50 || maxVolumeCapBytes != 1<<50 {
		t.Errorf("the typo guards are %d and %d bytes, want the 1024 x 1024 GB the page allows", maxDiskBytes, maxVolumeCapBytes)
	}
}
