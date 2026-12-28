package par2

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// packetBytes is one par2 packet with a correct MD5.
func packetBytes(set, typ [16]byte, body []byte) []byte {
	b := append([]byte(nil), magic...)
	b = binary.LittleEndian.AppendUint64(b, uint64(headerSize+len(body)))
	sum := md5.New()
	sum.Write(set[:])
	sum.Write(typ[:])
	sum.Write(body)
	b = sum.Sum(b)
	b = append(b, set[:]...)
	b = append(b, typ[:]...)
	return append(b, body...)
}

// oneFileSet is a set of one file of the given size, whose slices have the
// given checks, with n recovery slices of zeros.
func oneFileSet(sliceSize, size uint64, checks []Check, n int) []byte {
	var sums []byte
	for _, c := range checks {
		sums = append(sums, c.MD5[:]...)
		sums = binary.LittleEndian.AppendUint32(sums, c.CRC)
	}
	return setWithSums(sliceSize, size, sums, n)
}

func setWithSums(sliceSize, size uint64, sums []byte, n int) []byte {
	id := [16]byte{1}
	main := binary.LittleEndian.AppendUint64(nil, sliceSize)
	main = binary.LittleEndian.AppendUint32(main, 1)
	main = append(main, id[:]...)
	set := md5.Sum(main)

	desc := append(append([]byte(nil), id[:]...), make([]byte, 32)...)
	desc = binary.LittleEndian.AppendUint64(desc, size)
	desc = append(desc, "file.bin"...)
	ifsc := append(id[:], sums...)
	out := packetBytes(set, typeMain, main)
	out = append(out, packetBytes(set, typeFileDesc, desc)...)
	out = append(out, packetBytes(set, typeIFSC, ifsc)...)
	for e := range n {
		body := binary.LittleEndian.AppendUint32(nil, uint32(e))
		out = append(out, packetBytes(set, typeRecovery, append(body, make([]byte, sliceSize)...))...)
	}
	return out
}

func writeSet(t *testing.T, dir string, b []byte) string {
	t.Helper()
	p := filepath.Join(dir, "set.par2")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestASizeItsChecksumsDoNotCoverIsRefused(t *testing.T) {
	// The slices of this size take 4 bytes of checksums once 64 bits have
	// overflowed.
	overflows := setWithSums(4, 3689348814741910324, make([]byte, 4), 0)
	if _, err := Load(t.Context(), writeSet(t, t.TempDir(), overflows)); err == nil {
		t.Error("4 bytes of checksums were accepted for a file of exabytes")
	}
	for _, size := range []uint64{1<<63 - 1, 1 << 63, 0, 5} {
		p := writeSet(t, t.TempDir(), oneFileSet(4, size, make([]Check, 1), 0))
		if _, err := Load(t.Context(), p); err == nil {
			t.Errorf("a file of %d bytes with one checksum of 4 was accepted", size)
		}
	}
}

func TestAFileOfFalseHeadersIsGivenUp(t *testing.T) {
	set := oneFileSet(4, 4, make([]Check, 1), 0)
	head := packetBytes([16]byte{9}, typeRecovery, nil)
	const n = 1 << 16
	b := make([]byte, 0, n*headerSize+len(set))
	for i := range n {
		h := append([]byte(nil), head...)
		binary.LittleEndian.PutUint64(h[8:16], uint64((n-i)*headerSize))
		b = append(b, h...)
	}
	p := writeSet(t, t.TempDir(), append(b, set...))
	if _, err := Load(t.Context(), p); !errors.Is(err, ErrNoSet) {
		t.Fatalf("err = %v, want the search to end before the set at the end", err)
	}
}

func TestAPacketLongerThanItsFileCostsNothing(t *testing.T) {
	head := packetBytes([16]byte{9}, typeRecovery, nil)
	binary.LittleEndian.PutUint64(head[8:16], 1<<40)
	b := append(bytes.Repeat(head, 1<<15), oneFileSet(4, 4, make([]Check, 1), 2)...)
	s, err := Load(t.Context(), writeSet(t, t.TempDir(), b))
	if err != nil || len(s.Recovery) != 2 {
		t.Fatalf("the set behind the cut packets was not found: %v", err)
	}
}

func TestAnEndedContextStopsTheLoad(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Load(ctx, par2Files(t, filepath.Join("testdata", "release"))...); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestMorePacketsThanASetCanNeedAreRefused(t *testing.T) {
	var b []byte
	for i := range maxKept/maxPacket + 1 {
		body := make([]byte, maxPacket)
		body[0] = byte(i)
		b = append(b, packetBytes([16]byte{9}, typeIFSC, body)...)
	}
	_, err := Load(t.Context(), writeSet(t, t.TempDir(), b))
	if err == nil || errors.Is(err, ErrNoSet) {
		t.Fatalf("err = %v, want the file refused for its size", err)
	}
}

func TestARepairKeepsItsMatricesToTheMemoryBudget(t *testing.T) {
	const n = 1000
	dir := t.TempDir()
	s := load(t, writeSet(t, dir, oneFileSet(4, 4*n, make([]Check, n), n)))
	rep, err := Verify(t.Context(), s, []string{""}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	err = Repair(t.Context(), s, rep, dir, Options{Memory: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "memory") {
		t.Fatalf("err = %v, want the repair refused for its memory", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("the refused repair left %v", left)
	}
}

func TestSlicesAFileDoesNotReachAreMissing(t *testing.T) {
	const sliceSize, n = 1 << 16, 64
	zero := make([]byte, sliceSize)
	checks := make([]Check, n)
	for i := range checks {
		checks[i] = Check{MD5: md5.Sum(zero), CRC: crc32.ChecksumIEEE(zero)}
	}
	// The CRC of a slice nothing was read of.
	checks[n-1].CRC = 0
	dir := t.TempDir()
	s := load(t, writeSet(t, dir, oneFileSet(sliceSize, sliceSize*n, checks, 0)))
	file := filepath.Join(dir, "file.bin")
	if err := os.WriteFile(file, make([]byte, 5), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := Verify(t.Context(), s, s.Match([]string{file}), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Damaged() != n-1 {
		t.Errorf("%d slices are missing, want %d", rep.Damaged(), n-1)
	}
	var short *NotEnoughError
	if err := Repair(t.Context(), s, rep, dir, Options{}); !errors.As(err, &short) {
		t.Errorf("err = %v, want too few recovery slices", err)
	}
	if fi, err := os.Stat(file); err != nil || fi.Size() != 5 {
		t.Errorf("the file grew to %d bytes", fi.Size())
	}
}

func TestAnEndedContextStopsTheInversion(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, ok := invert(ctx, [][]uint16{{1}}); ok {
		t.Error("the inversion went on after its context ended")
	}
}
