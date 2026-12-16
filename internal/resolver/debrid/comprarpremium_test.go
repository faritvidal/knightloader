package debrid

import (
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// The pages are cut down from the live site: a visitor's navigation carries
// the login link, the login form posts to acoes/deslogado/logar.php and its
// refusal is the plain text below. The panel's answers follow JDownloader's
// BaixarPremiumNet.java.

const (
	comprarpremiumTestUser = "knight"
	comprarpremiumTestPass = "s3cret-pass"
	comprarpremiumTestKey  = "9b8c7d6e5f"
)

const comprarpremiumVisitorNav = `<ul><li class="active"><a href="/cadastro/"><span>Cadastro</span></a></li>
	<li class="active"><a href="/logar/"><span>Logar</span></a></li></ul>`

const comprarpremiumMemberNav = `<ul><li class="active"><a href="/minha-conta/"><span>Minha conta</span></a></li>
	<li class="active"><a href="/sair/"><span>Sair</span></a></li></ul>`

func comprarpremiumAt(base string) *ComprarPremium {
	c := NewComprarPremium(comprarpremiumTestUser, comprarpremiumTestPass)
	c.site, c.api = base, base+"/api/index.php"
	return c
}

// comprarpremiumServer serves the login, gives a member's navigation to a
// request with the session cookie, and hands pages and panel calls to
// answer.
func comprarpremiumServer(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, r *http.Request, member bool)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/logar/":
			_, _ = io.WriteString(w, `<form method="post" action="./acoes/deslogado/logar.php">
				<input type="text" name="login"><input type="password" name="senha"></form>`)
			return
		case "/acoes/deslogado/logar.php":
			if logins != nil {
				logins.Add(1)
			}
			if r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
				t.Error("the login was not sent the way the form's script sends it")
			}
			if r.PostFormValue("login") != comprarpremiumTestUser || r.PostFormValue("senha") != comprarpremiumTestPass {
				_, _ = io.WriteString(w, "Login/E-mail ou senha inválida")
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "utmhb", Value: comprarpremiumTestKey, Path: "/"})
			_, _ = io.WriteString(w, "1")
			return
		}
		c, err := r.Cookie("utmhb")
		answer(w, r, err == nil && c.Value == comprarpremiumTestKey)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestComprarPremiumUnlockSendsTheLinkAsHexWithTheSessionKey(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	var logins atomic.Int32
	srv := comprarpremiumServer(t, &logins, func(w http.ResponseWriter, r *http.Request, _ bool) {
		q := r.URL.Query()
		if r.URL.Path != "/api/index.php" || q.Get("cp") != "1" || q.Get("keypass") != comprarpremiumTestKey {
			t.Errorf("unexpected request: %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		if got, _ := hex.DecodeString(q.Get("link")); string(got) != link {
			t.Errorf("link decodes to %q, want the hoster link", got)
		}
		_, _ = io.WriteString(w, "https://srv3.baixarpremium.net/dl/4f2a/a.zip\n")
	})
	c := comprarpremiumAt(srv.URL)

	for range 2 {
		got, err := c.Unlock(context.Background(), link)
		if err != nil {
			t.Fatalf("Unlock: %v", err)
		}
		if got.URL != "https://srv3.baixarpremium.net/dl/4f2a/a.zip" {
			t.Errorf("Unlock = %+v, want the download link", got)
		}
	}
	if n := logins.Load(); n != 1 {
		t.Errorf("logged in %d times for two unlocks, want once", n)
	}
}

func TestComprarPremiumLogsInAgainWhenThePanelAsksForIt(t *testing.T) {
	var logins, unlocks atomic.Int32
	srv := comprarpremiumServer(t, &logins, func(w http.ResponseWriter, r *http.Request, _ bool) {
		if unlocks.Add(1) == 1 {
			_, _ = io.WriteString(w, "autenticacao")
			return
		}
		_, _ = io.WriteString(w, "https://srv3.baixarpremium.net/dl/x")
	})

	got, err := comprarpremiumAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc123")
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://srv3.baixarpremium.net/dl/x" || logins.Load() != 2 {
		t.Errorf("Unlock = %+v after %d logins, want the link after one fresh login", got, logins.Load())
	}
}

func TestComprarPremiumUnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := map[string]string{
		"Arquivo-nao-encontrado": "link is probably dead",
		"":                       "no direct link returned",
		"autenticacao":           "session was refused",
	}
	for body, want := range cases {
		srv := comprarpremiumServer(t, nil, func(w http.ResponseWriter, r *http.Request, _ bool) {
			_, _ = io.WriteString(w, body)
		})
		_, err := comprarpremiumAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc123")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Unlock answered %q = %v, want %q", body, err, want)
			continue
		}
		if strings.Contains(err.Error(), comprarpremiumTestKey) {
			t.Errorf("the session key leaked into %q", err)
		}
	}
}

func TestComprarPremiumHostsMapsThePackagesBareNames(t *testing.T) {
	srv := comprarpremiumServer(t, nil, func(w http.ResponseWriter, r *http.Request, member bool) {
		if r.URL.Path != "/contas-ativas/" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		if !member {
			_, _ = io.WriteString(w, comprarpremiumVisitorNav)
			return
		}
		_, _ = io.WriteString(w, comprarpremiumMemberNav+`<p>Você possui acesso premium aos servidores <span style="color:#090">1ficher, kee2share, Rapidgator, IcerBox, upload.example, evt</span></p>`)
	})

	hosts, err := comprarpremiumAt(srv.URL).Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	for _, want := range []string{"1fichier.com", "keep2share.cc", "rapidgator.net", "icerbox.com", "upload.example"} {
		if !hosts[want] {
			t.Errorf("Hosts is missing %q: %v", want, hosts)
		}
	}
	if len(hosts) != 5 {
		t.Errorf("Hosts = %v, want the unknown bare name left out", hosts)
	}
}

func TestComprarPremiumWithoutAPackageHasNoHostsAndReadsFree(t *testing.T) {
	srv := comprarpremiumServer(t, nil, func(w http.ResponseWriter, r *http.Request, member bool) {
		if !member {
			_, _ = io.WriteString(w, comprarpremiumVisitorNav)
			return
		}
		switch r.URL.Path {
		case "/contas-ativas/":
			_, _ = io.WriteString(w, comprarpremiumMemberNav+`<p class="advertising">Você não possui nenhum pacote de Conta Premium. <a href="/comprar/">Clique aqui</a></p>`)
		case "/gerador/":
			_, _ = io.WriteString(w, comprarpremiumMemberNav+`<p>Adquira um pacote para usar o gerador.</p>`)
		}
	})
	c := comprarpremiumAt(srv.URL)

	if _, err := c.Hosts(context.Background()); err == nil || !strings.Contains(err.Error(), "no premium package") {
		t.Errorf("Hosts = %v, want the missing package", err)
	}
	info, err := c.Account(context.Background())
	if err != nil || info.Tier != "free" {
		t.Errorf("Account = %+v, %v, want free", info, err)
	}
}

func TestComprarPremiumAccountWithTheGeneratorReadsPremium(t *testing.T) {
	srv := comprarpremiumServer(t, nil, func(w http.ResponseWriter, r *http.Request, member bool) {
		if !member {
			_, _ = io.WriteString(w, comprarpremiumVisitorNav)
			return
		}
		_, _ = io.WriteString(w, comprarpremiumMemberNav+`<textarea id="BaixarLinkstxt" name="links"></textarea>`)
	})

	info, err := comprarpremiumAt(srv.URL).Account(context.Background())
	if err != nil || info.Tier != "premium" {
		t.Errorf("Account = %+v, %v, want premium", info, err)
	}
}

func TestComprarPremiumAuthenticateReportsARefusedLogin(t *testing.T) {
	srv := comprarpremiumServer(t, nil, func(w http.ResponseWriter, r *http.Request, _ bool) {
		t.Errorf("a call went out after a refused login: %s", r.URL.Path)
	})
	c := comprarpremiumAt(srv.URL)
	c.pass = "wrong-password"

	err := c.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "login or password was refused") {
		t.Fatalf("Authenticate = %v, want the refused login", err)
	}
}

// baixarpremium.net shows its image captcha on every login, which is why only
// comprarpremium.com is offered. Should comprarpremium.com start doing the
// same, the login says so instead of failing as a wrong password.
func TestComprarPremiumSaysSoWhenTheLoginWantsACaptcha(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/logar/" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `<form action="./acoes/deslogado/logar.php"><IMG SRC="acoes/captcha.php"><input name="confirmacao"></form>`)
	}))
	defer srv.Close()

	err := comprarpremiumAt(srv.URL).Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "asks for a captcha") {
		t.Fatalf("Authenticate = %v, want the captcha named", err)
	}
}

func TestComprarPremiumAuthenticateWithoutALoginAsksForOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a request went out without a login: %s", r.URL.Path)
	}))
	defer srv.Close()
	c := comprarpremiumAt(srv.URL)
	c.user = ""

	if err := c.Authenticate(context.Background()); err == nil || !strings.Contains(err.Error(), "login and a password are required") {
		t.Fatalf("Authenticate = %v, want it to ask for both", err)
	}
}
