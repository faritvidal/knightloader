package app

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/filehost"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
	"github.com/junkerderprovinz/knightloader/internal/resolver/jd"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yetishare"
)

func TestYetiShareLoginsStayWithKnightLoaderUnderEveryDomain(t *testing.T) {
	var curated filehost.List
	for _, site := range yetishare.Sites {
		for _, host := range hostalias.Names(site.Host) {
			if !ownLogin(host) {
				t.Errorf("a login for %s goes to JD", host)
			}
			if !curated.Hoster(host) {
				t.Errorf("%s is missing from the login picker while JD is away", host)
			}
		}
	}
}

func TestAYetiShareLinkGoesToTheFreeClientAfterDebridAndBeforeJD(t *testing.T) {
	a := newCrawlApp(t, false)
	a.Registry.Register(jd.Resolver{})
	a.Registry.Register(debrid.Resolver{ServiceID: "alldebrid", Prio: 49, Hosts: map[string]bool{"megaup.net": true}})
	const link = "https://megaup.net/Cdq/BATIMDownardFall.rar"

	if got := chainIDs(a, link); len(got) < 3 || !slices.Equal(got[:3], []string{"alldebrid", "megaup-free", "jd"}) {
		t.Errorf("chain without a login = %v, want the debrid service, the free client, then JD", got)
	}
	if !a.HonoursCollisionPolicy("megaup") || !a.HonoursCollisionPolicy("megaup-free") {
		t.Error("the file the engine writes for MegaUp skips the collision policy")
	}
}
