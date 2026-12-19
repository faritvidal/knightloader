package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/rules"
	"github.com/junkerderprovinz/knightloader/internal/schedule"
)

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

// decimalEra is a settings file as a build that counted in thousands wrote it:
// every figure as the page took it then, and no sizeUnit key.
func decimalEra(t *testing.T, dir string) {
	t.Helper()
	s := Defaults()
	s.SpeedLimit = 30_000_000
	s.Torrent.UploadLimit = 250_000
	s.Torrent.MinFileSize = 40_000_000
	s.Quiet.SpeedLimit = 2_000_000
	s.Quiet.UploadLimit = 500_000
	s.Schedule = []schedule.Entry{{Days: []time.Weekday{time.Monday}, Start: "08:00", End: "18:00", Action: schedule.ActionLimit, Limit: 5_000_000}}
	s.Categories = []Category{{ID: "filme", Name: "Filme", SpeedLimit: 1_500_000, TorrentFiles: &TorrentFileRules{MinFileSize: 3_000}}}
	s.VolumeCap = 500_000_000_000
	s.VolumeCapThrottle = 10_485_760
	s.DiskReserve = 500_000_000
	s.DiskLowSpace = 1_234_567_890
	s.DiskCriticalSpace = 1_000_000_000
	s.LogFile.MaxMB = 8
	s.Ytdlp.Live.MaxMB = 100
	s.Packagizer.Rules = []rules.Rule{{Name: "big", Conditions: []rules.Condition{
		{Field: rules.FieldFilesize, Op: rules.OpBetween, Min: 700_000_000, Max: 2_000_000_000},
	}}}
	s.LinkFilter.Rules = []rules.Rule{{Name: "exact", Conditions: []rules.Condition{
		{Field: rules.FieldFilesize, Op: rules.OpEquals, Value: "1000000000"},
		{Field: rules.FieldFilesize, Op: rules.OpBetween, Min: 999},
		{Field: rules.FieldFilename, Op: rules.OpEquals, Value: "1000"},
	}, Action: rules.Action{Reject: true}}}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	delete(doc, "sizeUnit")
	if b, err = json.Marshal(doc); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func loaded(t *testing.T, dir string) Settings {
	t.Helper()
	st, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return st.Get()
}

func TestAFileFromTheDecimalEraReadsAsItWasTyped(t *testing.T) {
	dir := t.TempDir()
	decimalEra(t, dir)
	s := loaded(t, dir)
	pz := s.Packagizer.Rules[0].Conditions[0]
	lf := s.LinkFilter.Rules[0].Conditions
	for _, c := range []struct {
		what      string
		got, want int64
	}{
		{"speed limit, 30 MB/s", s.SpeedLimit, 30 << 20},
		{"upload limit, 250 kB/s", s.Torrent.UploadLimit, 250 << 10},
		{"smallest torrent file, 40 MB", s.Torrent.MinFileSize, 40 << 20},
		{"quiet speed, 2 MB/s", s.Quiet.SpeedLimit, 2 << 20},
		{"quiet upload, 500 kB/s", s.Quiet.UploadLimit, 500 << 10},
		{"schedule limit, 5 MB/s", s.Schedule[0].Limit, 5 << 20},
		{"category speed, 1.5 MB/s", s.Categories[0].SpeedLimit, 3 << 19},
		{"category torrent file, 3 kB", s.Categories[0].TorrentFiles.MinFileSize, 3 << 10},
		{"volume cap, 500 GB", s.VolumeCap, 500 << 30},
		{"volume throttle, shown as 10.49 MB/s", s.VolumeCapThrottle, 10_999_562},
		{"disk reserve, 0.5 GB", s.DiskReserve, 512 << 20},
		{"low space, shown as 1.23 GB", s.DiskLowSpace, 1_320_702_444},
		{"critical space, 1 GB", s.DiskCriticalSpace, 1 << 30},
		{"rule minimum, 700 MB", pz.Min, 700 << 20},
		{"rule maximum, 2 GB", pz.Max, 2 << 30},
		{"rule minimum under a kilobyte, shown as bytes", lf[1].Min, 999},
		{"log file, typed as 8 MB", int64(s.LogFile.MaxMB), 8},
		{"live recording, typed as 100 MB", int64(s.Ytdlp.Live.MaxMB), 100},
	} {
		if c.got != c.want {
			t.Errorf("%s reads %d bytes, want %d", c.what, c.got, c.want)
		}
	}
	if want := strconv.Itoa(1 << 30); lf[0].Value != want {
		t.Errorf("a rule for exactly 1 GB holds %q, want %q", lf[0].Value, want)
	}
	if lf[2].Value != "1000" {
		t.Errorf("a file name rule changed to %q", lf[2].Value)
	}
}

func TestTheConversionRunsOnce(t *testing.T) {
	dir := t.TempDir()
	decimalEra(t, dir)
	first := loaded(t, dir)
	again := loaded(t, dir)
	if again.SpeedLimit != first.SpeedLimit || again.DiskReserve != first.DiskReserve || again.VolumeCap != first.VolumeCap {
		t.Errorf("a second start converted again: %d, %d, %d after %d, %d, %d",
			again.SpeedLimit, again.DiskReserve, again.VolumeCap, first.SpeedLimit, first.DiskReserve, first.VolumeCap)
	}
}

func TestAFreshInstallStartsInStepsOf1024(t *testing.T) {
	dir := t.TempDir()
	st, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Get().DiskReserve; got != 512<<20 {
		t.Errorf("a fresh install keeps a reserve of %d bytes, want %d", got, 512<<20)
	}
	n := st.Get()
	n.SpeedLimit = 30 << 20
	if _, err := st.Set(n); err != nil {
		t.Fatal(err)
	}
	if got := loaded(t, dir); got.SpeedLimit != 30<<20 || got.DiskReserve != 512<<20 {
		t.Errorf("a file this build saved read back as %d and %d, want them as saved", got.SpeedLimit, got.DiskReserve)
	}
}

// A build that still wrote uploadLimitKiBs counted in steps of 1024, so a file
// it saved holds every figure as typed.
func TestAFileFromBeforeTheDecimalEraKeepsItsBytes(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, `{"speedLimit": 2097152, "diskReserve": 536870912, "torrent": {"uploadLimitKiBs": 512}}`)
	s := loaded(t, dir)
	if s.SpeedLimit != 2<<20 || s.DiskReserve != 512<<20 || s.Torrent.UploadLimit != 512<<10 {
		t.Errorf("the file reads %d, %d and %d, want the bytes it holds", s.SpeedLimit, s.DiskReserve, s.Torrent.UploadLimit)
	}
}
