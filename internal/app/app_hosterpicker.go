package app

import (
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/kvs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yetishare"
)

// pickerLeftOut are hosts JD keeps accounts for that keep no files of their
// own: Usenet servers, which have the Usenet card, leech and torrent services,
// a captcha solver, the scripts file sites are built on, JD's test entry and
// sites JD only reads links from.
//
// Entries are bare lower-case hostnames as JD names them, without www.
var pickerLeftOut = map[string]bool{
	"5eurousenet.com": true, "astraweb.com": true, "eweka.nl": true,
	"giganews.com": true, "hitnews.com": true, "iload-usenet.com": true, "maximumusenet.com": true,
	"newsdemon.com": true, "newsgroupdirect.com": true, "newshosting.com": true, "pureusenet.nl": true,
	"sunnyusenet.com": true, "thundernews.com": true, "tweaknews.eu": true, "usenet.farm": true,
	"usenetbucket.com": true, "usenetnow.net": true, "xsnews.nl": true,

	"baixarpremium.net": true, "cboxera.com": true, "conexaomega.com": true, "contasturbo.com": true,
	"linkgen.vip": true, "put.io": true, "rapidox.pl": true, "rapidtraffic.pl": true,
	"seedr.cc": true, "transload.me": true, "world-debrid.com": true, "zbigz.com": true,

	"imagetyperz.com": true,

	"cdnplus.org": true, "fhscript.com": true, "gopro.com": true, "oracle.com": true,
	"test.takefile.link": true, "workers.dev": true, "xfilesharing.com": true, "xvideosharing.com": true,
}

// ownNames name the hosters whose client code carries no name.
var ownNames = map[string]string{
	"alfafile.net":    "Alfafile",
	"filefactory.com": "FileFactory",
	"filer.net":       "Filer.net",
	"gigapeta.com":    "GigaPeta",
	"hitfile.net":     "Hitfile",
	"icerbox.com":     "Icerbox",
	"k2s.cc":          "Keep2Share",
	"turbobit.net":    "Turbobit",
	"upstore.net":     "Upstore",
	"webshare.cz":     "Webshare.cz",
}

// clientName is the name the client behind res goes by, "" where its code
// has none.
func clientName(res resolver.Resolver, be backend) string {
	if r, ok := res.(xfs.Resolver); ok {
		return r.Site.Name
	}
	if r, ok := res.(yetishare.Resolver); ok {
		return r.Backend.Client().Site().Name
	}
	if hb, ok := be.(*hoster.Backend); ok {
		return hb.Name
	}
	return ""
}

// hosterNames maps every domain of a hoster KnightLoader has a client for to
// the hoster's name. The KVS sites are left out, since their client's name is
// the script's.
func (a *App) hosterNames() map[string]string {
	out := map[string]string{}
	for host, name := range ownNames {
		for _, n := range hostalias.Names(host) {
			out[n] = name
		}
	}
	for _, res := range a.Registry.List() {
		hc, ok := res.(resolver.HosterClient)
		if !ok || res.Info().ID == kvs.ResolverID {
			continue
		}
		name := clientName(res, a.backendFor(res.Info().ID))
		if name == "" {
			continue
		}
		for _, d := range hc.Domains() {
			if strings.HasPrefix(d, "*.") {
				continue
			}
			for _, n := range hostalias.Names(d) {
				out[n] = name
			}
		}
	}
	return out
}

// hostName is what the picker calls host. A subdomain JD keeps apart, such as
// TakeFile's webcam.takefile.link, takes the hoster's name and its own.
func hostName(host string, names map[string]string) string {
	if name := names[host]; name != "" {
		return name
	}
	sub, parent, ok := strings.Cut(host, ".")
	if !ok || names[parent] == "" {
		return ""
	}
	// A name of three letters or fewer, such as vip, is an abbreviation.
	if len(sub) <= 3 {
		return names[parent] + " " + strings.ToUpper(sub)
	}
	words := strings.Split(sub, "-")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return names[parent] + " " + strings.Join(words, "-")
}
