package api

// GET /api/help: a self-describing index of the whole REST and WebSocket
// surface, read out of the registration table in routes.go rather than
// maintained by hand (see that file for why nothing may attach a route outside
// it). Being a read of the table, it cannot drift from what is reachable.

import (
	"net/http"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
)

// HelpIndex is what GET /api/help answers with.
type HelpIndex struct {
	Version    string `json:"version"`
	Deployment string `json:"deployment"`
	// About is one paragraph of orientation for somebody who has never seen
	// this API before: how it is guarded, and what "open" below means.
	About string `json:"about"`
	// RemoteAccess says how this instance is reached from outside its own
	// network.
	RemoteAccess string `json:"remoteAccess"`
	// Routes is the full table, sorted by path then method.
	Routes []Route `json:"routes"`
}

const helpAbout = "KnightLoader's REST and WebSocket API, generated from this build's own " +
	"route table so this page can never mention a route that is not actually reachable. " +
	"Everything under /api/ needs a session (a login cookie from POST /api/signin/v1/login) or a " +
	"Bearer token (POST /api/signin/v1/me/tokens) once a password is set, except the handful of routes " +
	"marked \"open\" below: those exist only to get you a session in the first place, or carry " +
	"their own credential in the request itself. With no password set, every route answers " +
	"unauthenticated, which is the default a fresh install starts in. A token carries some of " +
	"four rights (read, add, control, admin). Each route below names the one it needs in its " +
	"scope field, and a token without it is answered 403 with the missing right named; a " +
	"session has all four. Picking the folder downloads go to needs admin on any route, and a " +
	"call forwarded to another instance needs the right it would need on this one."

const helpRemoteAccess = "Instances and phones paired with the same connection phrase reach each " +
	"other from anywhere through a relay, the project's own or one you run yourself. A port " +
	"forward, reverse proxy or VPN works as well. GET /api/remote-access lists the addresses " +
	"this instance answers on, says whether a password protects them, and warns when it is " +
	"reachable from beyond this machine without one. POST /api/signin/v1/me/tokens makes a " +
	"token for one script or device, which can be revoked without touching the others."

func registerHelp(reg *Registry, a *app.App) {
	reg.Add(http.MethodGet, "/api/help",
		"this index: every route in this build, and how to reach it from outside the network",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, HelpIndex{
				Version:      buildinfo.Version,
				Deployment:   buildinfo.Deployment,
				About:        helpAbout,
				RemoteAccess: helpRemoteAccess,
				// Read on every request rather than captured at registration
				// time: registerHelp runs partway through registerAll, so a
				// snapshot taken there would miss the rest of the table.
				Routes: reg.Routes(),
			})
		})
}
