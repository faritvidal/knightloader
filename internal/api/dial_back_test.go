package api

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

var dialToken = strings.Repeat("0123456789abcdef", 2)

// phonePort listens as a phone does and asks a to connect there.
func phonePort(t *testing.T, a *app.App, calls http.Handler) (net.Listener, *dialBacks) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	d := newDialBacks(a, calls)
	d.allowed = func(to netip.AddrPort) bool { return to.Addr().IsLoopback() }
	askToConnect(t, d, ln.Addr().String())
	return ln, d
}

func askToConnect(t *testing.T, d *dialBacks, address string) {
	t.Helper()
	w := httptest.NewRecorder()
	d.ServeHTTP(w, groupCall(http.MethodPost, "/api/connect/dial", `{"address":"`+address+`","token":"`+dialToken+`"}`))
	if w.Code != http.StatusAccepted {
		t.Fatalf("the request to connect = %d %s, want 202", w.Code, w.Body)
	}
}

// taken is the next connection at ln once it has said its token.
func taken(t *testing.T, ln net.Listener) (net.Conn, *bufio.Reader) {
	t.Helper()
	_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(20 * time.Second))
	c, err := ln.Accept()
	if err != nil {
		t.Fatalf("no connection came: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	r := bufio.NewReader(c)
	if line, err := r.ReadString('\n'); err != nil || line != dialToken+"\n" {
		t.Fatalf("the connection began with %q (%v), want the token", line, err)
	}
	return c, r
}

func TestAPhoneReadsAFileOnConnectionsTheInstanceMakes(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	approve(t, a, "phone-player", member.KindMobile)
	ln, _ := phonePort(t, a, directCalls(a))

	for i := range 2 * dialBackConns {
		c, r := taken(t, ln)
		req, _ := directRequest(t, a, idAs("phone-player", member.KindMobile), member.KindMobile, keyOf("phone-player"),
			relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks"})
		if err := req.Write(c); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(r, req)
		if err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
		_, err = io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || err != nil {
			t.Fatalf("call %d = %d (%v), want 200", i+1, resp.StatusCode, err)
		}
		if _, err := r.ReadByte(); err != io.EOF {
			t.Errorf("after its answer connection %d gave %v, want it closed", i+1, err)
		}
	}
}

func TestAConnectionToAPhoneServesDirectCallsAlone(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	ln, _ := phonePort(t, a, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))

	for _, c := range []struct {
		path string
		want int
	}{{"/api/tasks", http.StatusNotFound}, {group.DirectPath, http.StatusTeapot}} {
		conn, r := taken(t, ln)
		_, _ = io.WriteString(conn, "GET "+c.path+" HTTP/1.0\r\n\r\n")
		resp, err := http.ReadResponse(r, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s = %d, want %d", c.path, resp.StatusCode, c.want)
		}
	}
}

func TestAPhoneAtANewAddressLosesTheOldConnections(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	old, d := phonePort(t, a, http.NotFoundHandler())
	_, r := taken(t, old)
	next, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = next.Close() })

	askToConnect(t, d, next.Addr().String())

	if _, err := r.ReadByte(); err != io.EOF {
		t.Errorf("the old connection gave %v, want it closed", err)
	}
	taken(t, next)
}

func TestAnInstanceConnectsToPhonesOnItsNetworkAlone(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	d := newDialBacks(a, http.NotFoundHandler())

	for _, address := range []string{"127.0.0.1:80", "[::1]:80", "169.254.169.254:80", "93.184.216.34:80", "0.0.0.0:80", "192.168.1.5:0", "192.168.1.5", "nas.local:80", ""} {
		w := httptest.NewRecorder()
		d.ServeHTTP(w, groupCall(http.MethodPost, "/api/connect/dial", `{"address":"`+address+`","token":"`+dialToken+`"}`))
		if w.Code != http.StatusBadRequest {
			t.Errorf("address %q = %d, want 400", address, w.Code)
		}
	}
	for _, token := range []string{"", "short", strings.Repeat("G", 32), dialToken + "\\r\\n"} {
		w := httptest.NewRecorder()
		d.ServeHTTP(w, groupCall(http.MethodPost, "/api/connect/dial", `{"address":"192.168.1.5:80","token":"`+token+`"}`))
		if w.Code != http.StatusBadRequest {
			t.Errorf("token %q = %d, want 400", token, w.Code)
		}
	}
}

func TestOnlyAPhoneHasTheInstanceConnectToIt(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	body := []byte(`{"address":"127.0.0.1:80","token":"` + dialToken + `"}`)

	for _, c := range []struct {
		label string
		kind  member.Kind
		want  int
	}{
		{"nas-mine", member.KindInstance, http.StatusForbidden},
		{"browser-mine", member.KindExtension, http.StatusForbidden},
		{"phone-mine", member.KindMobile, http.StatusBadRequest},
	} {
		if status, out := signedBody(t, a, c.label, c.kind)(http.MethodPost, "/api/connect/dial", body); status != c.want {
			t.Errorf("%s = %d %s, want %d", c.label, status, out, c.want)
		}
	}
	resp, err := http.Post(srv.URL+"/api/connect/dial", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("a browser = %d, want 403", resp.StatusCode)
	}
}
