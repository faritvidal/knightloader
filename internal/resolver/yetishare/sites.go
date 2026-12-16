package yetishare

import (
	"net/url"
	"regexp"
	"slices"
)

// Sites are the hosters KnightLoader downloads from with this package. The
// premium connections follow what JDownloader's plugin allows each one.
var Sites = []*Site{
	{ID: "megaup", Name: "MegaUp", Host: "megaup.net", Link: megaUpLink},
	{ID: "onecloudfile", Name: "1Cloud File", Host: "1cloudfile.com", Link: oneCloudFileLink},
	{ID: "onefilesharing", Name: "1FileSharing", Host: "1filesharing.com"},
	{ID: "asdocs", Name: "ASDocs", Host: "asdocs.net"},
	{ID: "bippupload", Name: "BippUpload", Host: "bippupload.com"},
	{ID: "bowfile", Name: "BowFile", Host: "bowfile.com"},
	{ID: "cnubis", Name: "Cnubis", Host: "cnubis.com"},
	{ID: "cyberfile", Name: "CyberFile", Host: "cyberfile.me"},
	{ID: "dasan", Name: "DASAN", Host: "dasan.co"},
	{ID: "devdrive", Name: "Devdrive", Host: "devdrive.cloud"},
	{ID: "dz4up", Name: "DZ4Up", Host: "dz4up.com", PremiumConns: 1},
	{ID: "fhscript", Name: "FHScript", Host: "fhscript.com"},
	{ID: "fileknot", Name: "FileKnot", Host: "fileknot.io"},
	{ID: "filestank", Name: "FilesTank", Host: "filestank.com", WWW: true},
	{ID: "filezog", Name: "FileZOG", Host: "filezog.com", PremiumConns: 1},
	{ID: "fireload", Name: "Fireload", Host: "fireload.com", WWW: true},
	{ID: "gfxfile", Name: "GFXFile", Host: "gfxfile.com", WWW: true, PremiumConns: 1},
	{ID: "iceyfile", Name: "IceyFile", Host: "iceyfile.com"},
	{ID: "imgporn", Name: "ImgPorn", Host: "imgporn.to", Link: imgPornLink},
	{ID: "iosddl", Name: "iOSddl", Host: "iosddl.net", PremiumConns: 2},
	{ID: "iwarazip", Name: "iwara.zip", Host: "iwara.zip"},
	{ID: "koramaup", Name: "KoramaUp", Host: "koramaup.com"},
	{ID: "loadedfiles", Name: "LoadedFiles", Host: "loadedfiles.net"},
	{ID: "mediafile", Name: "Mediafile", Host: "mediafile.cc"},
	{ID: "megadb", Name: "MegaDB", Host: "megadb.net", OwnReferer: true},
	{ID: "mundofile", Name: "MundoFile", Host: "mundofile.com", PlainHTTP: true, PremiumConns: 1},
	{ID: "mundofileinfo", Name: "MundoFile.info", Host: "mundofile.info", PlainHTTP: true, PremiumConns: 1},
	{ID: "rapidshareio", Name: "Rapidshare.io", Host: "rapidshare.io"},
	{ID: "rapidstone", Name: "Rapid Stone", Host: "rapidstone.com"},
	{ID: "sbupload", Name: "SBUpload", Host: "sbupload.com"},
	{ID: "shareplace", Name: "SharePlace", Host: "shareplace.org", PremiumConns: 10},
	{ID: "sqzfile", Name: "SQZFILE", Host: "sqzfile.com", PremiumConns: 1},
	{ID: "syncsonline", Name: "Syncs Online", Host: "syncs.online", PremiumConns: 1},
	{ID: "truefile", Name: "TrueFile", Host: "truefile.cc"},
	{ID: "udrop", Name: "udrop", Host: "udrop.com", WWW: true},
	{ID: "ultimbox", Name: "UltimBox", Host: "ultimbox.org"},
	{ID: "xenupload", Name: "Xenupload", Host: "xenupload.com"},
}

var (
	megaUpCall  = regexp.MustCompile(`Create URL\s*DeObfuscate_String_and_Create_Form_With_Mhoa_URL\(\s*'([^']*)'\s*,\s*'([^']*)'`)
	megaUpLinks = []*regexp.Regexp{
		regexp.MustCompile(`"btn btn-default" href="(https?://[^"]+)`),
		regexp.MustCompile(`btn btn--?primary. href=.(https?://[^"']+)`),
	}
)

// megaUpLink rebuilds the link MegaUp's page puts together in its script
// from pieces of two strings, each read backwards.
func megaUpLink(page string) string {
	if m := megaUpCall.FindStringSubmatch(page); m != nil {
		d1, d2 := m[1], m[2]
		// The script slices at fractions, which JavaScript rounds down.
		q := float64(len(d1)) / 4
		id := reverse(d1[:int(q)]) + reverse(d1[int(q*2):int(q*3)])
		if len(d2) > 3 {
			id += reverse(d2[3 : (len(d2)+3)/2])
		}
		return "https://download.megaup.net/?idurl=" + url.QueryEscape(id)
	}
	if m := first(megaUpLinks, page); m != nil {
		return m[1]
	}
	return ""
}

func reverse(s string) string {
	b := []byte(s)
	slices.Reverse(b)
	return string(b)
}

var hexLink = regexp.MustCompile(`"([a-f0-9]{40,})"`)

// oneCloudFileLink decodes the link 1Cloud File's page writes as hex.
func oneCloudFileLink(page string) string {
	for _, m := range hexLink.FindAllStringSubmatch(page, -1) {
		if link := xorLink(m[1]); link != "" {
			return link
		}
	}
	return ""
}

var imgPornTrigger = regexp.MustCompile(`triggerFileDownload\((\d+),\s*'([a-f0-9]{64})`)

// imgPornLink is the download page ImgPorn's button opens, which takes the
// file's hash beside its number.
func imgPornLink(page string) string {
	m := imgPornTrigger.FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	return "/page/direct_download.php?" + url.Values{"fileId": {m[1]}, "fileHash": {m[2]}}.Encode()
}
