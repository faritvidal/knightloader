package browserhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Host is the server's end of the host process.
type Host struct {
	dir  string
	conn *net.UnixConn
}

// request is one packet to the host. A run carries the pipes Chromium speaks
// DevTools on and both kinds carry a socket for the answer.
type request struct {
	Run bool `json:"run"`
	// Profile names a folder in the host's own.
	Profile string   `json:"profile"`
	Args    []string `json:"args,omitempty"`
}

type answer struct {
	Error string `json:"error,omitempty"`
}

const answerTimeout = 20 * time.Second

// Start starts the host for the Chromium at binary and gives it its folder in
// dataDir, with the profiles an earlier version kept as the server's account.
// It needs root. On an error nothing was moved, and Chromium can run as the
// server's account.
func Start(dataDir, binary string) error {
	h, err := start(dataDir, binary, &syscall.Credential{Uid: UID, Gid: GID})
	if err != nil {
		return err
	}
	running = h
	return nil
}

func start(dataDir, binary string, as *syscall.Credential) (*Host, error) {
	data, err := os.OpenRoot(dataDir)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	made := data.Mkdir(folder, 0o700)
	if made != nil && !errors.Is(made, fs.ErrExist) {
		return nil, made
	}
	if err := data.Lchown(folder, int(as.Uid), int(as.Gid)); err != nil {
		if made == nil {
			_ = data.Remove(folder)
		}
		return nil, err
	}
	h, err := spawn(filepath.Join(dataDir, folder), binary, as)
	if err != nil {
		if made == nil {
			_ = data.Remove(folder)
		}
		return nil, err
	}
	if err := takeOver(data, as); err != nil {
		log.Printf("sign-in browser: could not hand over every file of its profiles: %v", err)
	}
	return h, nil
}

// takeOver moves in what Chromium kept beside the server's sign-in sessions
// while it ran as the server, and gives everything in the folder to the
// browser's account. A chown -R of the data folder on the host takes it away.
func takeOver(data *os.Root, as *syscall.Credential) error {
	const old = "signinbrowser"
	var errs []error
	entries, _ := fs.ReadDir(data.FS(), old)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		to := filepath.Join(folder, e.Name())
		if _, err := data.Lstat(to); err == nil {
			continue
		}
		if err := data.Rename(filepath.Join(old, e.Name()), to); err != nil {
			errs = append(errs, err)
		}
	}
	errs = append(errs, fs.WalkDir(data.FS(), folder, func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := e.Info()
		if err != nil {
			return err
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok || st.Uid == as.Uid && st.Gid == as.Gid {
			return nil
		}
		// Where the kernel lets it, the browser can link a file of the server's
		// into its folder. Chromium itself makes no hard links.
		if !e.IsDir() && st.Nlink > 1 {
			return nil
		}
		return data.Lchown(name, int(as.Uid), int(as.Gid))
	}))
	return errors.Join(errs...)
}

// spawn starts the host process and waits until it can write its folder.
func spawn(dir, binary string, as *syscall.Credential) (*Host, error) {
	conn, theirs, err := socketPair()
	if err != nil {
		return nil, err
	}
	defer theirs.Close()
	cmd := exec.Command("/proc/self/exe", Arg, dir, binary)
	cmd.Args[0] = Arg
	cmd.Dir = "/"
	cmd.Env = hostEnv(os.Environ(), dir)
	cmd.Stderr = os.Stderr
	cmd.ExtraFiles = []*os.File{theirs}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: as}
	if err := cmd.Start(); err != nil {
		conn.Close()
		return nil, err
	}
	if err := readAnswer(conn); err != nil {
		conn.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	go func() {
		err := cmd.Wait()
		log.Printf("sign-in browser: its host process ended (%v), restart KnightLoader to sign in again", err)
	}()
	return &Host{dir: dir, conn: conn}, nil
}

// hostEnv is what the browser's account gets to see of the environment, which
// holds passwords and keys of the server's.
func hostEnv(env []string, home string) []string {
	kept := []string{"HOME=" + home}
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if slices.Contains([]string{"PATH", "TZ", "LANG", "LANGUAGE"}, name) || strings.HasPrefix(name, "LC_") {
			kept = append(kept, kv)
		}
	}
	return kept
}

// Dir is the folder the host keeps the profiles in. The server cannot look
// into it.
func (h *Host) Dir() string { return h.dir }

// Launch starts Chromium on the profile with the DevTools pipe on r and w.
// stop waits a moment for a browser already closing, then kills it, and
// returns once it is gone. The end of ctx kills it too.
func (h *Host) Launch(ctx context.Context, profile string, args []string) (r, w *os.File, stop func(), err error) {
	toBrowser, w, err := os.Pipe()
	if err != nil {
		return nil, nil, nil, err
	}
	defer toBrowser.Close()
	r, fromBrowser, err := os.Pipe()
	if err != nil {
		w.Close()
		return nil, nil, nil, err
	}
	defer fromBrowser.Close()
	life, err := h.ask(request{Run: true, Profile: profile, Args: args}, toBrowser, fromBrowser)
	if err != nil {
		w.Close()
		r.Close()
		return nil, nil, nil, err
	}
	unhook := context.AfterFunc(ctx, func() { _ = life.CloseWrite() })
	return r, w, sync.OnceFunc(func() {
		unhook()
		_ = life.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := life.Read(make([]byte, 1)); errors.Is(err, os.ErrDeadlineExceeded) {
			_ = life.CloseWrite()
			_ = life.SetReadDeadline(time.Now().Add(answerTimeout))
			_, _ = life.Read(make([]byte, 1))
		}
		life.Close()
	}), nil
}

// Clear deletes the profile with every cookie in it.
func (h *Host) Clear(profile string) error {
	life, err := h.ask(request{Profile: profile})
	if err != nil {
		return err
	}
	return life.Close()
}

// ask sends req with files and returns the socket its answer came on, which
// the host closes when what it did for req is over.
func (h *Host) ask(req request, files ...*os.File) (*net.UnixConn, error) {
	life, theirs, err := socketPair()
	if err != nil {
		return nil, err
	}
	defer theirs.Close()
	body, err := json.Marshal(req)
	if err != nil {
		life.Close()
		return nil, err
	}
	fds := []int{int(theirs.Fd())}
	for _, f := range files {
		fds = append(fds, int(f.Fd()))
	}
	_, _, err = h.conn.WriteMsgUnix(body, syscall.UnixRights(fds...), nil)
	if err == nil {
		err = readAnswer(life)
	}
	if err != nil {
		life.Close()
		return nil, err
	}
	return life, nil
}

func readAnswer(c *net.UnixConn) error {
	_ = c.SetReadDeadline(time.Now().Add(answerTimeout))
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if errors.Is(err, io.EOF) {
		return errors.New("browserhost: the host process ended")
	}
	if err != nil {
		return err
	}
	_ = c.SetReadDeadline(time.Time{})
	var a answer
	if err := json.Unmarshal(buf[:n], &a); err != nil {
		return err
	}
	if a.Error != "" {
		return errors.New("browserhost: " + a.Error)
	}
	return nil
}

func sendAnswer(c *net.UnixConn, err error) {
	var a answer
	if err != nil {
		a.Error = err.Error()
	}
	body, _ := json.Marshal(a)
	_, _ = c.Write(body)
}

// socketPair is a connected pair whose packets keep their borders: one end for
// this process, the other for the one it is passed to.
func socketPair() (*net.UnixConn, *os.File, error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	theirs := os.NewFile(uintptr(fds[1]), "browserhost")
	ours, err := unixConn(os.NewFile(uintptr(fds[0]), "browserhost"))
	if err != nil {
		theirs.Close()
		return nil, nil, err
	}
	return ours, theirs, nil
}

func unixConn(f *os.File) (*net.UnixConn, error) {
	defer f.Close()
	c, err := net.FileConn(f)
	if err != nil {
		return nil, err
	}
	u, ok := c.(*net.UnixConn)
	if !ok {
		c.Close()
		return nil, fmt.Errorf("browserhost: %s is no unix socket", f.Name())
	}
	return u, nil
}
