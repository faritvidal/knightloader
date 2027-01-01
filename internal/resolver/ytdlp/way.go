package ytdlp

import (
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// Way is how one run of yt-dlp reaches the network.
type Way struct {
	// Proxy is the HTTP proxy the run goes through.
	Proxy *url.URL
	// Sockets is the SOCKS5 proxy its WebSockets go through, which yt-dlp
	// opens through no other kind. It is nil where none was asked for.
	Sockets *url.URL
	// Close ends the way once the run has ended.
	Close func()
}

// socketSites are the pages whose stream yt-dlp fetches over a WebSocket.
var socketSites = regexp.MustCompile(`(?i)^https?://((sp\.)?live2?\.nicovideo\.jp|live\.fc2\.com)/`)

// webProtocols keeps an ffmpeg that yt-dlp starts from opening a connection
// that would go past the proxy.
var webProtocols = []string{"--downloader-args", "ffmpeg_i:-protocol_whitelist http,https,httpproxy,tcp,tls,crypto,data,pipe,fd"}

// args are the arguments that send a run through w and what it is given on its
// standard input, as other programs on the machine can read an argument.
func (w Way) args(limit httpx.Scope) (args []string, conf string) {
	if limit == httpx.ScopePublic {
		args = webProtocols
	}
	if w.Sockets != nil {
		return args, ""
	}
	return append([]string{"--config-locations", "-"}, args...), "--proxy \"" + w.Proxy.String() + "\"\n"
}

// environ is this process's environment without its proxies, which ffmpeg
// would prefer to w. A run that opens WebSockets finds w there, since --proxy
// names one proxy for everything.
func (w Way) environ() []string {
	var env []string
	for _, e := range os.Environ() {
		name, _, _ := strings.Cut(e, "=")
		if !strings.HasSuffix(strings.ToLower(name), "_proxy") {
			env = append(env, e)
		}
	}
	if w.Sockets != nil {
		for _, scheme := range []string{"http", "https", "all"} {
			env = append(env, scheme+"_proxy="+w.Proxy.String())
		}
		for _, scheme := range []string{"ws", "wss"} {
			env = append(env, scheme+"_proxy="+w.Sockets.String())
		}
	}
	return env
}
