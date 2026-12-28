package par2

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/collide"
)

// NotEnoughError is a set with more damaged slices than recovery slices to
// rebuild them from.
type NotEnoughError struct {
	Damaged, Recovery int
}

func (e *NotEnoughError) Error() string {
	return fmt.Sprintf("par2: %d slices are damaged or missing, and the recovery files hold %d", e.Damaged, e.Recovery)
}

// ErrMismatch is a rebuilt file whose hash is not the one the set gives it.
// It happens when a file taken as whole was not.
var ErrMismatch = errors.New("par2: a repaired file does not match its hash")

const defaultMemory = 256 << 20

// Repair rebuilds every slice rep names as bad, writing it into its file in
// place, creates a missing file in dir, cuts a file to its size, and then
// checks each file it wrote against the hash the set gives it.
//
// Each damaged slice is the solution of a linear system over GF(2^16) with
// one equation per recovery slice used. The work goes through the slices a
// stretch of bytes at a time, as wide as the memory budget allows: the
// recovery slices' stretches are read, every intact slice's stretch is
// multiplied in, and the damaged slices' stretches come out of the inverted
// system. The rows are split over the workers.
func Repair(ctx context.Context, s *Set, rep *Report, dir string, o Options) error {
	type target struct {
		file  int
		slice int
	}
	var lost []target
	var globals []int
	isLost := map[int]bool{}
	for i, f := range rep.Files {
		for _, b := range f.Bad {
			g := s.Files[i].first + b
			lost = append(lost, target{i, b})
			globals = append(globals, g)
			isLost[g] = true
		}
	}
	k := len(lost)
	if k > len(s.Recovery) {
		return &NotEnoughError{Damaged: k, Recovery: len(s.Recovery)}
	}

	budget := o.Memory
	if budget <= 0 {
		budget = defaultMemory
	}
	// Three matrices of k by k words are held while the system is solved.
	if need := 6 * int64(k) * int64(k); need > budget {
		return fmt.Errorf("par2: rebuilding %d slices takes %d MiB of memory, more than the %d MiB a repair may use", k, need>>20, budget>>20)
	}
	consts := inputConstants(s.Slices())
	var rows []Recovery
	var inv [][]uint16
	if k > 0 {
		var ok bool
		rows, inv, ok = solve(ctx, s, consts, globals)
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("par2: the recovery slices cannot rebuild these %d slices", k)
		}
	}

	// Every file that is written is opened for writing, a missing one is
	// created, and each is given its size, so a short file reads as zeros
	// where it ends and the rebuilt slices fit.
	files := make([]*os.File, len(s.Files))
	defer func() {
		for _, f := range files {
			if f != nil {
				f.Close()
			}
		}
	}()
	var written []int
	for i, f := range s.Files {
		r := &rep.Files[i]
		fix := r.Path == "" || len(r.Bad) > 0 || r.Size != f.Size
		var err error
		switch {
		case r.Path == "":
			// The name comes from the set and dir may hold other releases, so
			// a file already there under it is somebody else's and keeps its
			// bytes; the rebuilt one takes the next free name.
			name := collide.SafeName(collide.BaseName(f.Name))
			if name == "" {
				return fmt.Errorf("par2: the set names a file %q that cannot be created", f.Name)
			}
			var claim collide.Result
			claim, err = collide.Reserve(filepath.Join(dir, name), collide.Rename)
			r.Path, files[i] = claim.Path, claim.File
		case fix:
			files[i], err = os.OpenFile(r.Path, os.O_RDWR, 0)
		default:
			files[i], err = os.Open(r.Path)
		}
		if err != nil {
			return err
		}
		if fix {
			if err := files[i].Truncate(f.Size); err != nil {
				return err
			}
			r.Size = f.Size
			written = append(written, i)
		}
	}

	var check int64
	for _, i := range written {
		check += s.Files[i].Size
	}
	present := s.Slices() - k
	m := newMeter(int64(present+2*k)*s.SliceSize+check, o.Progress)

	if k > 0 {
		workers := o.workers()
		const reads = 3
		width := (budget - 2*int64(k)*int64(k)) / int64(k+workers+reads)
		width = max(8, min(width, s.SliceSize)) &^ 7

		type input struct {
			file  int
			slice int
			c     uint16
		}
		inputs := make([]input, 0, present)
		for i, f := range s.Files {
			for b := range f.Checks {
				if g := f.first + b; !isLost[g] {
					inputs = append(inputs, input{i, b, consts[g]})
				}
			}
		}
		recovery := map[string]*os.File{}
		defer func() {
			for _, f := range recovery {
				f.Close()
			}
		}()
		for _, row := range rows {
			if recovery[row.Path] == nil {
				f, err := os.Open(row.Path)
				if err != nil {
					return err
				}
				recovery[row.Path] = f
			}
		}

		acc := make([][]byte, k)
		for r := range acc {
			acc[r] = make([]byte, width)
		}
		parts := split(k, workers)
		for off := int64(0); off < s.SliceSize; off += width {
			n := min(width, s.SliceSize-off)
			for r, row := range rows {
				if _, err := recovery[row.Path].ReadAt(acc[r][:n], row.Offset+off); err != nil {
					return fmt.Errorf("par2: reading a recovery slice: %w", err)
				}
			}
			m.add(int64(k) * n)

			// One goroutine reads the intact slices ahead while the workers
			// multiply in the one before.
			type piece struct {
				in  int
				buf []byte
				err error
			}
			pool := make(chan []byte, reads)
			for range reads {
				pool <- make([]byte, width)
			}
			pieces := make(chan piece, reads)
			rctx, stop := context.WithCancel(ctx)
			go func() {
				defer close(pieces)
				for in, x := range inputs {
					var buf []byte
					select {
					case buf = <-pool:
					case <-rctx.Done():
						return
					}
					err := readSlice(files[x.file], s.Files[x.file], s.SliceSize, x.slice, off, buf[:n])
					select {
					case pieces <- piece{in, buf, err}:
					case <-rctx.Done():
						return
					}
				}
			}()
			var failed error
			for p := range pieces {
				if failed == nil {
					failed = p.err
				}
				if failed == nil {
					failed = ctx.Err()
				}
				if failed != nil {
					stop()
					continue
				}
				c := inputs[p.in].c
				var wg sync.WaitGroup
				for _, part := range parts {
					wg.Go(func() {
						var t mulTable
						for r := part[0]; r < part[1]; r++ {
							t.set(gfPow(c, rows[r].Exponent))
							t.mulAdd(acc[r][:n], p.buf[:n])
						}
					})
				}
				wg.Wait()
				pool <- p.buf
				m.add(n)
			}
			stop()
			if failed != nil {
				return failed
			}

			var (
				wg   sync.WaitGroup
				mu   sync.Mutex
				werr error
			)
			for _, part := range split(k, workers) {
				wg.Go(func() {
					var t mulTable
					out := make([]byte, n)
					for c := part[0]; c < part[1]; c++ {
						clear(out)
						for r := range k {
							t.set(inv[c][r])
							t.mulAdd(out, acc[r][:n])
						}
						tg := lost[c]
						f := s.Files[tg.file]
						start := int64(tg.slice) * s.SliceSize
						valid := min(s.SliceSize, f.Size-start)
						if off < valid {
							if _, err := files[tg.file].WriteAt(out[:min(n, valid-off)], start+off); err != nil {
								mu.Lock()
								if werr == nil {
									werr = err
								}
								mu.Unlock()
							}
						}
					}
				})
			}
			wg.Wait()
			if werr != nil {
				return werr
			}
			m.add(int64(k) * n)
		}
	}

	for _, i := range written {
		if err := files[i].Sync(); err != nil {
			return err
		}
		h := md5.New()
		if _, err := io.Copy(h, ctxReader{ctx, io.NewSectionReader(files[i], 0, s.Files[i].Size)}); err != nil {
			return err
		}
		m.add(s.Files[i].Size)
		if [16]byte(h.Sum(nil)) != s.Files[i].Hash {
			return fmt.Errorf("%w: %s", ErrMismatch, s.Files[i].Name)
		}
		rep.Files[i].Bad = nil
	}
	m.finish()
	return nil
}

// readSlice reads the stretch of slice b of file f that starts off bytes into
// the slice, with zeros past the end of the file's data.
func readSlice(r *os.File, f File, sliceSize int64, b int, off int64, buf []byte) error {
	start := int64(b)*sliceSize + off
	valid := max(0, min(int64(len(buf)), f.Size-start))
	n, err := r.ReadAt(buf[:valid], start)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	clear(buf[n:])
	return nil
}

// split cuts n rows into at most parts runs of about the same length.
func split(n, parts int) [][2]int {
	parts = max(1, min(parts, n))
	out := make([][2]int, 0, parts)
	for p := range parts {
		out = append(out, [2]int{p * n / parts, (p + 1) * n / parts})
	}
	return out
}

// solve picks k recovery slices whose equations can be solved for the lost
// slices and returns them with the inverse of their matrix. The first k are
// tried first, as nearly always works; when their matrix is singular the
// others are taken in until k independent rows are found.
func solve(ctx context.Context, s *Set, consts []uint16, lost []int) ([]Recovery, [][]uint16, bool) {
	k := len(lost)
	row := func(r Recovery) []uint16 {
		out := make([]uint16, k)
		for c, g := range lost {
			out[c] = gfPow(consts[g], r.Exponent)
		}
		return out
	}
	matrix := func(rows []Recovery) [][]uint16 {
		m := make([][]uint16, len(rows))
		for i, r := range rows {
			m[i] = row(r)
		}
		return m
	}
	rows := s.Recovery[:k]
	if inv, ok := invert(ctx, matrix(rows)); ok {
		return rows, inv, true
	}
	// Gaussian elimination over the candidates, keeping each row that is not
	// a combination of the ones kept before it.
	var basis [][]uint16
	var lead []int
	rows = nil
	for _, r := range s.Recovery {
		if ctx.Err() != nil {
			return nil, nil, false
		}
		v := row(r)
		for i, b := range basis {
			if f := v[lead[i]]; f != 0 {
				for j := range v {
					v[j] ^= gfMul(f, b[j])
				}
			}
		}
		p := -1
		for j, x := range v {
			if x != 0 {
				p = j
				break
			}
		}
		if p < 0 {
			continue
		}
		d := v[p]
		for j := range v {
			v[j] = gfDiv(v[j], d)
		}
		basis = append(basis, v)
		lead = append(lead, p)
		rows = append(rows, r)
		if len(rows) == k {
			inv, ok := invert(ctx, matrix(rows))
			return rows, inv, ok
		}
	}
	return nil, nil, false
}
