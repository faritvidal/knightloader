package torrent

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/bencode"
)

const plainMagnet = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"

func TestHostsAreEveryPlaceATorrentHasItsClientConnectTo(t *testing.T) {
	magnet := plainMagnet + "&tr=udp%3A%2F%2Ftracker.example%3A80&TR.2=http%3A%2F%2F192.168.1.1%2Fa&ws=http%3A%2F%2Fseed.example%2F&x.pe=10.0.0.5:6881&dht=router.example:6881"
	want := []string{"tracker.example", "192.168.1.1", "seed.example", "10.0.0.5", "router.example"}
	got, err := Hosts(magnet)
	slices.Sort(got)
	slices.Sort(want)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Hosts of the magnet = %q, %v; want %q", got, err, want)
	}

	file, err := bencode.Encode(map[string]any{
		"announce":      "http://tracker.example/announce",
		"announce-list": []any{[]any{"http://tracker.example/announce"}, []any{"udp://192.168.1.1:80"}},
		"nodes":         []any{[]any{"10.0.0.5", int64(6881)}},
		"url-list":      "http://seed.example/",
	})
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"tracker.example", "192.168.1.1", "seed.example", "10.0.0.5"}
	if got, err := Hosts(EncodeBytes(file)); err != nil || !slices.Equal(got, want) {
		t.Errorf("Hosts of the file = %q, %v; want %q", got, err, want)
	}

	if got, err := Hosts(EncodeBytes([]byte("d8:url-list2:ab5:nodesl8:10.0.0.5ee"))); err == nil {
		t.Errorf("a file that is only partly readable gave %q", got)
	}
}

func TestTheHostOfAnAddressIsTheOneTheClientConnectsTo(t *testing.T) {
	for address, want := range map[string]string{
		"http://192.168.1.1:8080/%zz":             "192.168.1.1",
		"http://192.168.1.1:80:90/announce":       "192.168.1.1",
		"http://seed.example?a:b@192.168.1.1/":    "192.168.1.1",
		"http://user:secret@tracker.example/":     "tracker.example",
		"udp://[fd00::1]:80/announce":             "fd00::1",
		"udp://tracker.example:80%2Fannounce":     "tracker.example",
		" http://tracker_1.example?passkey=a%zz ": "tracker_1.example",
		"http://münchen.example/announce":         "münchen.example",
	} {
		got, err := Hosts(plainMagnet + "&tr=" + url.QueryEscape(address))
		if err != nil || !slices.Equal(got, []string{want}) {
			t.Errorf("Hosts of %q = %q, %v; want %q", address, got, err, want)
		}
	}
	for _, text := range []string{"** [DHT] **", "http:///announce", ""} {
		if got, err := Hosts(plainMagnet + "&tr=" + url.QueryEscape(text)); err != nil || len(got) != 0 {
			t.Errorf("Hosts of %q = %q, %v; want none", text, got, err)
		}
	}
}

func TestATorrentWithAnAddressOfNoClearHostHasNoHosts(t *testing.T) {
	for _, arg := range []string{
		"tr=http://192.168.1.1 x/", "tr=http://192.168.1.%31/", "tr=http://127.1/", "tr=http://0x7f000001:8080/",
		"tr=http://2130706433/", "tr=http://192.168.001.001/", "tr=http://a:b@192.168.1.1:80@seed.example/",
		"tr=http://192.168.1.1@seed.example/", "ws=http://[::1/", "x.pe=::1:80", "dht=127.1:6881",
	} {
		name, value, _ := strings.Cut(arg, "=")
		if got, err := Hosts(plainMagnet + "&" + name + "=" + url.QueryEscape(value)); err == nil {
			t.Errorf("%s gave %q", arg, got)
		}
	}
}

func TestATorrentNamesALimitedNumberOfHosts(t *testing.T) {
	seeds := func(n int) string {
		list := []any{"http://seed0.example/a", "http://seed0.example/b"}
		for i := 1; i < n; i++ {
			list = append(list, fmt.Sprintf("http://seed%d.example/", i))
		}
		file, err := bencode.Encode(map[string]any{"url-list": list})
		if err != nil {
			t.Fatal(err)
		}
		return EncodeBytes(file)
	}
	if got, err := Hosts(seeds(MaxTrackers)); err != nil || len(got) != MaxTrackers {
		t.Errorf("%d web seeds gave %d hosts, %v", MaxTrackers, len(got), err)
	}
	if got, err := Hosts(seeds(MaxTrackers + 1)); err == nil {
		t.Errorf("one web seed too many gave %d hosts", len(got))
	}
}

func TestNumberedTrackersOfAMagnetAreRead(t *testing.T) {
	md, err := (Resolver{}).Describe(plainMagnet + "&tr.1=http%3A%2F%2Fbanned.example%2Fannounce&TR=udp%3A%2F%2Ftracker.example%3A80")
	if err != nil {
		t.Fatal(err)
	}
	if _, banned := Banned(md.Trackers, []string{"banned.example"}); !banned || len(md.Trackers) != 2 {
		t.Errorf("trackers = %q, want both", md.Trackers)
	}
}

func TestAMagnetOfMoreThanOneLineIsRefused(t *testing.T) {
	for _, raw := range []string{"\n", "\r\n", "\t"} {
		if _, err := (Resolver{}).Describe(plainMagnet + "&x=" + raw + "https://other.example/a.torrent"); !errors.Is(err, ErrBadMagnet) {
			t.Errorf("Describe with %q in it = %v, want it refused", raw, err)
		}
	}
}

func TestAFileWhoseTrackerCarriesAPasskeyIsPrivate(t *testing.T) {
	if !Private(Metadata{Trackers: []string{"https://private.example/announce.php?passkey=secret"}}) {
		t.Error("a tracker with a passkey was taken for a public one")
	}
	if Private(Metadata{Trackers: []string{"udp://tracker.example:80/announce"}}) {
		t.Error("a public tracker was taken for a private one")
	}
}
