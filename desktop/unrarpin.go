package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/nwaples/rardecode/v2"

	"github.com/junkerderprovinz/knightloader/internal/extract"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
)

// The installer puts UnRAR beside the program, but a release zip holds the
// program alone, so an installed copy that updates itself would keep the
// UnRAR it was first installed with. Each update check brings it up to the
// version this build pins in unrar.json, the file scripts/desktop.mjs bundles
// from.

//go:embed unrar.json
var unrarJSON []byte

type unrarPin struct {
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Program string `json:"program"`
}

func unrarPins() (map[string]unrarPin, error) {
	var pins map[string]unrarPin
	err := json.Unmarshal(unrarJSON, &pins)
	return pins, err
}

// pinVersion reads the version from RARLAB's file names, such as
// winrar-x64-723.exe for 7.23, the shape scripts/pins/update-pins.mjs holds
// the pins to.
var pinVersion = regexp.MustCompile(`-(\d)(\d\d)\.(?:exe|tar\.gz)$`)

func (p unrarPin) version() string {
	m := pinVersion.FindStringSubmatch(p.URL)
	if m == nil {
		return ""
	}
	return m[1] + "." + m[2]
}

var unrarFile = func() string {
	if runtime.GOOS == "windows" {
		return "UnRAR.exe"
	}
	return "unrar"
}()

// unrarVersionOf is the version an UnRAR prints. The tests stand in for it.
var unrarVersionOf = extract.UnrarVersionOf

// maxUnrarPackage is far above the few megabytes RARLAB's packages take.
const maxUnrarPackage = 64 << 20

// updateUnrar brings the UnRAR beside the running program to the pinned
// version. macOS has nothing to do, since its bundle carries UnRAR and an
// update replaces the bundle whole.
func (up *updater) updateUnrar(ctx context.Context) {
	if runtime.GOOS == "darwin" {
		return
	}
	pins, err := unrarPins()
	if err != nil {
		up.logf("update: reading the UnRAR pins: %v", err)
		return
	}
	key := "windows"
	if runtime.GOOS != "windows" {
		key = runtime.GOOS + "-" + runtime.GOARCH
	}
	pin, ok := pins[key]
	if !ok {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	replaced, err := refreshUnrar(ctx, up.u.Client, pin, filepath.Dir(exe))
	switch {
	case err != nil:
		up.logf("update: UnRAR %s: %v", pin.version(), err)
	case replaced:
		up.logf("update: UnRAR %s is in place", pin.version())
	}
}

// refreshUnrar replaces the UnRAR in dir with the one pin names when their
// versions differ, and reports whether it did. A folder without UnRAR gets
// none, since the copy there came without it.
func refreshUnrar(ctx context.Context, client *http.Client, pin unrarPin, dir string) (bool, error) {
	target := filepath.Join(dir, unrarFile)
	if _, err := os.Stat(target); err != nil {
		return false, nil
	}
	want := pin.version()
	if want == "" || unrarVersionOf(target) == want {
		return false, nil
	}

	pkg, err := os.CreateTemp(dir, "."+unrarFile+".update-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(pkg.Name())
	err = fetchPinned(ctx, client, pin, pkg)
	if cerr := pkg.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return false, err
	}

	fresh, err := os.CreateTemp(dir, "."+unrarFile+".update-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(fresh.Name())
	if strings.HasSuffix(pin.URL, ".tar.gz") {
		err = programFromTarball(pkg.Name(), pin.Program, fresh)
	} else {
		err = programFromRAR(pkg.Name(), pin.Program, fresh)
	}
	if cerr := fresh.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(fresh.Name(), 0o755)
	}
	if err == nil {
		err = fsretry.Rename(fresh.Name(), target)
	}
	return err == nil, err
}

func fetchPinned(ctx context.Context, client *http.Client, pin unrarPin, out io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pin.URL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", pin.URL, resp.Status)
	}
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, sum), io.LimitReader(resp.Body, maxUnrarPackage)); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != pin.SHA256 {
		return fmt.Errorf("%s has checksum %s, the pin says %s", pin.URL, got, pin.SHA256)
	}
	return nil
}

func programFromTarball(pkg, name string, out io.Writer) error {
	f, err := os.Open(pkg)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("the package holds no %s", name)
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg && path.Clean(h.Name) == name {
			_, err = io.Copy(out, tr)
			return err
		}
	}
}

// programFromRAR takes the program out of WinRAR's package, which is a RAR
// archive behind a self-extracting stub.
func programFromRAR(pkg, name string, out io.Writer) error {
	r, err := rardecode.OpenReader(pkg)
	if err != nil {
		return err
	}
	defer r.Close()
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("the package holds no %s", name)
		}
		if err != nil {
			return err
		}
		if !h.IsDir && h.Name == name {
			_, err = io.Copy(out, r)
			return err
		}
	}
}
