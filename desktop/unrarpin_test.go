package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func rarlinuxPackage(t *testing.T, program string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{"rar/unrar": program, "rar/license.txt": "licence"} {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// servePin serves pkg as RARLAB's package of UnRAR 7.24 and returns its pin.
func servePin(t *testing.T, pkg []byte, sum []byte) unrarPin {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(pkg) }))
	t.Cleanup(srv.Close)
	return unrarPin{URL: srv.URL + "/rar/rarlinux-x64-724.tar.gz", SHA256: hex.EncodeToString(sum), Program: "rar/unrar"}
}

// installedUnrar puts an UnRAR that says it is version in a folder of its own.
func installedUnrar(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, unrarFile), []byte("unrar "+version), 0o755); err != nil {
		t.Fatal(err)
	}
	prev := unrarVersionOf
	t.Cleanup(func() { unrarVersionOf = prev })
	unrarVersionOf = func(bin string) string {
		data, _ := os.ReadFile(bin)
		if string(data) == "unrar "+version {
			return version
		}
		return "new"
	}
	return dir
}

func TestAnUpdatedProgramBringsTheUnrarItPinsBesideIt(t *testing.T) {
	pkg := rarlinuxPackage(t, "unrar 7.24")
	sum := sha256.Sum256(pkg)
	pin := servePin(t, pkg, sum[:])
	dir := installedUnrar(t, "7.23")

	replaced, err := refreshUnrar(context.Background(), http.DefaultClient, pin, dir)
	if err != nil || !replaced {
		t.Fatalf("refreshUnrar = %v, %v, want the 7.24 in place", replaced, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, unrarFile)); string(data) != "unrar 7.24" {
		t.Errorf("UnRAR holds %q", data)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("the folder holds %d files, want UnRAR alone", len(entries))
	}
}

func TestTheUnrarPinnedAlreadyIsLeftAlone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("downloaded the UnRAR that is in place")
	}))
	t.Cleanup(srv.Close)
	pin := unrarPin{URL: srv.URL + "/rar/rarlinux-x64-724.tar.gz", Program: "rar/unrar"}
	dir := installedUnrar(t, "7.24")

	if replaced, err := refreshUnrar(context.Background(), http.DefaultClient, pin, dir); err != nil || replaced {
		t.Fatalf("refreshUnrar = %v, %v, want nothing done", replaced, err)
	}
}

func TestAProgramWithoutUnrarBesideItGetsNone(t *testing.T) {
	pkg := rarlinuxPackage(t, "unrar 7.24")
	sum := sha256.Sum256(pkg)
	pin := servePin(t, pkg, sum[:])
	dir := t.TempDir()

	if replaced, err := refreshUnrar(context.Background(), http.DefaultClient, pin, dir); err != nil || replaced {
		t.Fatalf("refreshUnrar = %v, %v, want nothing done", replaced, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("the folder holds %d files, want none", len(entries))
	}
}

func TestAnUnrarThatFailsItsChecksumIsNotPutInPlace(t *testing.T) {
	pkg := rarlinuxPackage(t, "unrar 7.24")
	sum := sha256.Sum256([]byte("something else"))
	pin := servePin(t, pkg, sum[:])
	dir := installedUnrar(t, "7.23")

	if _, err := refreshUnrar(context.Background(), http.DefaultClient, pin, dir); err == nil {
		t.Fatal("refreshUnrar took a package that failed its checksum")
	}
	if data, _ := os.ReadFile(filepath.Join(dir, unrarFile)); string(data) != "unrar 7.23" {
		t.Errorf("UnRAR holds %q", data)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("the folder holds %d files, want UnRAR alone", len(entries))
	}
}

func TestTheBuildPinsAnUnrarForWindowsAndLinux(t *testing.T) {
	pins, err := unrarPins()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"windows", "linux-amd64"} {
		if v := pins[key].version(); v == "" {
			t.Errorf("the %s pin names no version: %+v", key, pins[key])
		}
	}
}
