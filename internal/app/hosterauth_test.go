package app

// The hoster/debrid split, at the one place it is decided: which hosts the
// "add a login" picker offers.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/hosterauth"
)

// A catalogue link with www. must still match JD's plugin id without it, as for
// premiumize.me.
func TestDebridServicesAreFilteredDespiteWWW(t *testing.T) {
	skip := debridServiceDomains()

	// Only meaningful while the catalogue link really carries www.
	var whereURL string
	for _, svc := range accounts.Catalogue {
		if svc.ID == "premiumize" {
			whereURL = svc.WhereURL
		}
	}
	if !strings.Contains(whereURL, "www.") {
		t.Skipf("premiumize's WhereURL no longer carries www. (%q)", whereURL)
	}

	for _, host := range []string{"premiumize.me", "www.premiumize.me", "PREMIUMIZE.ME"} {
		if !skip[serviceKey(host)] {
			t.Errorf("serviceKey(%q) is not in the debrid skip set; it would be offered as a hoster login as well", host)
		}
	}
	// A real hoster still comes through.
	if skip[serviceKey("ddownload.com")] {
		t.Error("ddownload.com is being filtered out as a debrid service")
	}
}

// pickerFromJD answers JD's hoster list with hosts and returns what the picker
// offers, by id.
func pickerFromJD(t *testing.T, hosts ...string) map[string]hosterauth.Host {
	t.Helper()
	list, err := json.Marshal(map[string][]string{"data": hosts})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/accounts/listPremiumHoster" {
			_, _ = w.Write(list)
			return
		}
		_, _ = w.Write([]byte(`{"data":null}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("KL_JD", srv.URL)
	a := newQueueApp(t)
	offered := map[string]hosterauth.Host{}
	for _, h := range a.HosterHosts(context.Background()) {
		offered[h.ID] = h
	}
	return offered
}

// The picker takes JD's list and offers no multihoster: the closed ones and
// LeechAll have no client here, and the others are debrid services of
// KnightLoader's own.
func TestHosterPickerOffersNoMultihoster(t *testing.T) {
	multis := []string{"dailyleech.com", "www.multivip.net", "debridplanet.com", "simply-debrid.com",
		"leechall.io", "mydebrid.com", "zevera.com"}
	offered := pickerFromJD(t, append(multis, "ddownload.com")...)
	for _, multi := range multis {
		if _, ok := offered[multi]; ok {
			t.Errorf("%s is offered as a hoster login", multi)
		}
	}
	if _, ok := offered["ddownload.com"]; !ok {
		t.Error("ddownload.com is missing from the picker")
	}
}

// A hoster login is for a site that keeps files. Usenet servers have a card of
// their own, and leech and torrent services, captcha solvers and the scripts
// file sites are built on keep none.
func TestHosterPickerOffersOnlySitesThatKeepFiles(t *testing.T) {
	others := []string{"eweka.nl", "newshosting.com", "genericusenet", "world-debrid.com", "seedr.cc", "put.io",
		"zbigz.com", "imagetyperz.com", "xfilesharing.com", "fhscript.com", "workers.dev", "gopro.com"}
	offered := pickerFromJD(t, append(others, "ddownload.com")...)
	for _, host := range others {
		if _, ok := offered[host]; ok {
			t.Errorf("%s is offered as a hoster login", host)
		}
	}
	if _, ok := offered["ddownload.com"]; !ok {
		t.Error("ddownload.com is missing from the picker")
	}
}

// A login buys nothing on a site yt-dlp or a client of KnightLoader's own takes
// files from without one, and TakeFile is left out with every subdomain it runs.
func TestHosterPickerLeavesOutSitesThatNeedNoLogin(t *testing.T) {
	dropped := []string{"facebook.com", "soundcloud.com", "imgur.com", "spankbang.com", "drive.google.com", "dropbox.com",
		"takefile.link", "webcam.takefile.link"}
	offered := pickerFromJD(t, append(dropped, "ddownload.com")...)
	for _, host := range dropped {
		if _, ok := offered[host]; ok {
			t.Errorf("%s is offered as a hoster login", host)
		}
	}
	if _, ok := offered["ddownload.com"]; !ok {
		t.Error("ddownload.com is missing from the picker")
	}
}

// JD names a hoster by its domain. The picker shows the name KnightLoader's own
// client goes by, and the domain where there is none.
func TestHosterPickerNamesAHosterByItsOwnName(t *testing.T) {
	offered := pickerFromJD(t, "ddownload.com", "wetafiles.com", "k2s.cc", "turbobit.net", "camwhores.tv", "nofiles.example",
		"webcam.wetafiles.com", "vip.wetafiles.com", "mega-rip.wetafiles.com")
	for host, want := range map[string]string{
		"ddownload.com":   "ddownload",
		"wetafiles.com":   "WetaFiles",
		"k2s.cc":          "Keep2Share",
		"turbobit.net":    "Turbobit",
		"camwhores.tv":    "camwhores.tv",
		"nofiles.example": "nofiles.example",

		"webcam.wetafiles.com":   "WetaFiles Webcam",
		"vip.wetafiles.com":      "WetaFiles VIP",
		"mega-rip.wetafiles.com": "WetaFiles Mega-Rip",
	} {
		if got := offered[host].Label; got != want {
			t.Errorf("%s is named %q, want %q", host, got, want)
		}
	}
}

// A debrid service in the catalogue without a client would take a key and then
// route nothing, and a client without a catalogue entry could never get one.
func TestEveryDebridServiceInTheCatalogueHasAClient(t *testing.T) {
	built := map[string]bool{}
	for _, s := range debridServices {
		built[s.id] = true
	}
	for _, svc := range accounts.Catalogue {
		if svc.Group != accounts.GroupDebrid || svc.ID == "torbox" {
			continue
		}
		if !built[svc.ID] {
			t.Errorf("catalogue service %q has no entry in debridServices", svc.ID)
		}
		delete(built, svc.ID)
	}
	for id := range built {
		t.Errorf("debridServices builds %q, which the catalogue does not offer", id)
	}
}

// The smaller multihosters KnightLoader speaks to itself leave the hoster
// picker, including CocoLeech, whose key page is on a subdomain.
func TestNativeMultihostersLeaveTheHosterPicker(t *testing.T) {
	skip := debridServiceDomains()
	for _, host := range []string{"cocoleech.com", "deepbrid.com", "mega-debrid.eu", "mydebrid.com", "premium.rpnet.biz", "zevera.com"} {
		if !skip[serviceKey(host)] {
			t.Errorf("%s is still offered as a hoster login", host)
		}
	}
}

// A multihoster that lists YouTube must not take it from yt-dlp, which gives
// the link its variant rows and title; TorBox's own streaming entries count
// as media sites too.
func TestDebridHostListsLeaveMediaSitesToYtdlp(t *testing.T) {
	torboxAll := map[string]bool{"rapidgator.net": true, "vk.com": true}
	torboxFiles := map[string]bool{"rapidgator.net": true}
	media := knownMediaSites(torboxAll, torboxFiles)

	listed := map[string]bool{"youtube.com": true, "youtu.be": true, "soundcloud.com": true, "vk.com": true, "katfile.com": true}
	got := withoutHosts(listed, media)
	if len(got) != 1 || !got["katfile.com"] {
		t.Errorf("routed hosts = %v, want only katfile.com", got)
	}
	if !listed["youtube.com"] {
		t.Error("withoutHosts changed the list it was given")
	}
}
