package browserhost

// The tests of the browser's own account need root. The server-race job in
// .github/workflows/ci.yml runs them with sudo.

import (
	"bufio"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == Arg {
		if err := Main(os.Args[2:]); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

// self is the account the tests run as.
func self() *syscall.Credential {
	return &syscall.Credential{Uid: uint32(os.Getuid()), Gid: uint32(os.Getgid()), NoSetGroups: true}
}

// openFolder is a folder every account may enter, which t.TempDir is not.
func openFolder(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "browserhost-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// chromium writes a shell script that stands in for the browser.
func chromium(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(openFolder(t), "chromium")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func hostAt(t *testing.T, data, binary string, as *syscall.Credential) *Host {
	t.Helper()
	h, err := start(data, binary, as)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.conn.Close() })
	return h
}

// lines reads what the browser wrote until every process holding its pipe is
// gone.
func lines(t *testing.T, r *os.File) []string {
	t.Helper()
	_ = r.SetReadDeadline(time.Now().Add(20 * time.Second))
	b, err := io.ReadAll(io.LimitReader(r, 64<<10))
	if err != nil {
		t.Fatalf("after %q: %v", b, err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestABrowserGetsItsArgumentsItsPipesAndAnUnlockedProfile(t *testing.T) {
	h := hostAt(t, t.TempDir(), chromium(t, `read -r asked <&3
echo "$asked back, $1 $2" >&4
ls -A "$HOME/shop" >&4
`), self())
	profile := filepath.Join(h.Dir(), "shop")
	if err := os.Mkdir(profile, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Cookies", "SingletonLock"} {
		if err := os.WriteFile(filepath.Join(profile, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r, w, stop, err := h.Launch(t.Context(), "shop", []string{"--one", "--two"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if _, err := io.WriteString(w, "hello\n"); err != nil {
		t.Fatal(err)
	}
	if got, want := lines(t, r), []string{"hello back, --one --two", "Cookies"}; !slices.Equal(got, want) {
		t.Errorf("the browser wrote %q, want %q", got, want)
	}
	stop()
}

func TestABrowserSeesNoneOfTheServersVariables(t *testing.T) {
	t.Setenv("KL_AUTH_PASSWORD", "dummy")
	t.Setenv("TZ", "Europe/Berlin")
	h := hostAt(t, t.TempDir(), chromium(t, "env >&4\n"), self())
	r, w, stop, err := h.Launch(t.Context(), "shop", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	env := lines(t, r)
	stop()
	for _, want := range []string{"TZ=Europe/Berlin", "HOME=" + h.Dir()} {
		if !slices.Contains(env, want) {
			t.Errorf("the browser's environment lacks %s", want)
		}
	}
	if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "KL_") }) {
		t.Error("the browser reads the server's KL_ variables")
	}
}

func TestStoppingABrowserEndsItsWholeProcessGroup(t *testing.T) {
	for _, c := range []struct {
		name string
		end  func(cancel, stop func())
	}{
		{"stop", func(_, stop func()) { stop() }},
		{"the end of the context", func(cancel, _ func()) { cancel() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := hostAt(t, t.TempDir(), chromium(t, "sleep 600 &\necho up >&4\nwait\n"), self())
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			r, w, stop, err := h.Launch(ctx, "shop", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			defer w.Close()
			_ = r.SetReadDeadline(time.Now().Add(20 * time.Second))
			if up, err := bufio.NewReader(r).ReadString('\n'); up != "up\n" {
				t.Fatalf("the browser wrote %q: %v", up, err)
			}
			c.end(cancel, stop)
			if rest := lines(t, r); rest[0] != "" {
				t.Errorf("the browser went on to write %q", rest)
			}
			stop()
		})
	}
}

func TestABrowserThatCannotStartIsAnError(t *testing.T) {
	h := hostAt(t, t.TempDir(), "/no/such/chromium", self())
	if _, _, _, err := h.Launch(t.Context(), "shop", nil); err == nil {
		t.Error("the missing browser started")
	}
}

func TestAProfileOutsideTheFolderIsRefused(t *testing.T) {
	h := hostAt(t, t.TempDir(), chromium(t, "exit 0\n"), self())
	for _, name := range []string{"", ".", "..", "../downloads", "a/b", "/etc"} {
		if err := h.Clear(name); err == nil {
			t.Errorf("%q was cleared", name)
		}
		if _, _, _, err := h.Launch(t.Context(), name, nil); err == nil {
			t.Errorf("a browser started on %q", name)
		}
	}
}

func TestClearDeletesOneProfile(t *testing.T) {
	h := hostAt(t, t.TempDir(), chromium(t, "exit 0\n"), self())
	for _, name := range []string{"shop", "other"} {
		if err := os.MkdirAll(filepath.Join(h.Dir(), name, "Default"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Clear("shop"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(h.Dir(), "shop")); !os.IsNotExist(err) {
		t.Errorf("the cleared profile is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.Dir(), "other", "Default")); err != nil {
		t.Error(err)
	}
}

func TestProfilesMoveOutOfTheServersFolderAndItsSessionsStay(t *testing.T) {
	data := t.TempDir()
	old := filepath.Join(data, "signinbrowser")
	if err := os.MkdirAll(filepath.Join(old, "profile-chromium", "Default"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "sessions.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h := hostAt(t, data, chromium(t, "exit 0\n"), self())
	for _, path := range []string{filepath.Join(h.Dir(), "profile-chromium", "Default"), filepath.Join(old, "sessions.json")} {
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(filepath.Join(old, "profile-chromium")); !os.IsNotExist(err) {
		t.Errorf("the profile also stayed behind: %v", err)
	}
}

func TestTheBrowserRunsAsItsOwnAccountAndCannotReadTheServersFiles(t *testing.T) {
	needsRoot(t)
	data := openFolder(t)
	writeKey(t, data)
	h := hostAt(t, data, chromium(t, `grep -E '^(Uid|Gid|Groups|CapEff|NoNewPrivs):' /proc/self/status | tr -s '\t ' ' ' | sed 's/ $//' >&4
cat "$HOME/../key.json" >&4 2>/dev/null || echo refused >&4
touch "$HOME/shop/made"
`), &syscall.Credential{Uid: UID, Gid: GID})
	r, w, stop, err := h.Launch(t.Context(), "shop", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	want := []string{
		"Uid: 59749 59749 59749 59749",
		"Gid: 59749 59749 59749 59749",
		"Groups:",
		"CapEff: 0000000000000000",
		"NoNewPrivs: 1",
		"refused",
	}
	if got := lines(t, r); !slices.Equal(got, want) {
		t.Errorf("the browser saw %q, want %q", got, want)
	}
	stop()
	for _, name := range []string{"", "shop", "shop/made"} {
		path := filepath.Join(h.Dir(), name)
		wantOwner(t, path, UID)
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s is open to others: %v", path, fi.Mode())
		}
	}
}

func TestTheHandoverGivesTheBrowserItsFilesAndNoneOfTheServers(t *testing.T) {
	needsRoot(t)
	data := openFolder(t)
	key := writeKey(t, data)
	profile := filepath.Join(data, folder, "shop")
	if err := os.MkdirAll(profile, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profile, "Cookies"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(key, filepath.Join(profile, "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(key, filepath.Join(profile, "pointed")); err != nil {
		t.Fatal(err)
	}
	hostAt(t, data, chromium(t, "exit 0\n"), &syscall.Credential{Uid: UID, Gid: GID})
	wantOwner(t, filepath.Join(profile, "Cookies"), UID)
	wantOwner(t, key, 0)
}

func TestADataFolderTheBrowserCannotEnterIsLeftAsItWas(t *testing.T) {
	needsRoot(t)
	data := openFolder(t)
	old := filepath.Join(data, "signinbrowser", "profile-chromium")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := start(data, "/bin/true", &syscall.Credential{Uid: UID, Gid: GID}); err == nil {
		t.Fatal("the host started in a folder it cannot enter")
	}
	if _, err := os.Stat(filepath.Join(data, folder)); !os.IsNotExist(err) {
		t.Errorf("the new folder stayed: %v", err)
	}
	wantOwner(t, old, 0)
}

func needsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
}

// writeKey puts a file only its owner may read where the server keeps its key.
func writeKey(t *testing.T, data string) string {
	t.Helper()
	key := filepath.Join(data, "key.json")
	if err := os.WriteFile(key, []byte("sealed"), 0o600); err != nil {
		t.Fatal(err)
	}
	return key
}

func wantOwner(t *testing.T, path string, uid uint32) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Sys().(*syscall.Stat_t).Uid; got != uid {
		t.Errorf("%s belongs to %d, want %d", path, got, uid)
	}
}
