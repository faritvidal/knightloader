package app

// AddContainerCnL is the entrance for Click'n'Load v1 ("addcrypted"): the
// "crypted" field is a DLC, which only a build with the DLC key opens.

import (
	"errors"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/container"
)

// A build without the DLC key turns a well-formed DLC away with that reason,
// and stages nothing.
func TestAddContainerCnLWithoutTheDLCKeyRefuses(t *testing.T) {
	if container.CanOpenDLC() {
		t.Skip("this build carries the DLC key")
	}
	a := newCrawlApp(t, false)
	err := a.AddContainerCnL([]byte(strings.Repeat("QUJD", 30)), "pkg", "")
	if !errors.Is(err, container.ErrNoDLCKey) {
		t.Fatalf("err = %v, want container.ErrNoDLCKey", err)
	}
	if n := len(a.Tasks()); n != 0 {
		t.Errorf("staged %d tasks from a refused container", n)
	}
}

// An empty "crypted" field is refused before anything opens it.
func TestAddContainerCnLRefusesEmptyContent(t *testing.T) {
	a := newCrawlApp(t, false)
	if err := a.AddContainerCnL(nil, "pkg", ""); err == nil {
		t.Fatal("AddContainerCnL(nil, ...) returned no error")
	}
}

// Something that is not a DLC gets the reason it is not, rather than the key's.
func TestAddContainerCnLRefusesWhatIsNoDLC(t *testing.T) {
	a := newCrawlApp(t, false)
	err := a.AddContainerCnL([]byte("<html>not found</html>"), "pkg", "")
	if err == nil || errors.Is(err, container.ErrNoDLCKey) {
		t.Fatalf("err = %v, want the file refused as no DLC", err)
	}
}

func TestAPagesContainerBringsInNoMagnetAndNothingOfTheHomeNetwork(t *testing.T) {
	a := newCrawlApp(t, false)
	created := a.AddPageContainer([]string{
		"https://host.example/one.bin",
		"magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567",
		"http://192.168.1.1/two.bin",
	}, "pkg", "https://203.0.113.9", nil)
	if len(created) != 1 || created[0].URL != "https://host.example/one.bin" {
		t.Errorf("staged %d links, want the one on the internet alone", len(created))
	}
}
