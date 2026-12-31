package browserhost

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const prSetNoNewPrivs = 38

// Main is the host process: it serves the socket on descriptor 3 until the
// server is gone. args are the folder for the profiles and the Chromium.
func Main(args []string) error {
	if len(args) != 2 {
		return errors.New("browserhost: started by hand")
	}
	conn, err := unixConn(os.NewFile(3, "browserhost"))
	if err != nil {
		return err
	}
	defer conn.Close()
	syscall.Umask(0o077)
	// Alpine's Chromium brings a setuid helper, which would be a way to root.
	_, _, errno := syscall.AllThreadsSyscall(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0)
	if errno != 0 && errno != syscall.ENOTSUP {
		err = errno
	}
	if err == nil {
		err = writable(args[0])
	}
	sendAnswer(conn, err)
	if err != nil {
		return err
	}
	return serve(conn, args[0], args[1])
}

func writable(dir string) error {
	f, err := os.CreateTemp(dir, ".check-*")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

func serve(conn *net.UnixConn, dir, binary string) error {
	body, rights := make([]byte, 64<<10), make([]byte, syscall.CmsgSpace(3*4))
	for {
		n, oobn, _, _, err := conn.ReadMsgUnix(body, rights)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		files, err := passed(rights[:oobn])
		if err != nil {
			return err
		}
		var req request
		if err := json.Unmarshal(body[:n], &req); err != nil {
			return err
		}
		life, err := unixConn(files[0])
		if err != nil {
			return err
		}
		go func() {
			defer life.Close()
			if req.Run {
				run(life, dir, binary, req, files[1:])
				return
			}
			path, err := profile(dir, req.Profile)
			if err == nil {
				err = os.RemoveAll(path)
			}
			sendAnswer(life, err)
		}()
	}
}

// passed are the files that came with a packet, at least the socket for its
// answer. Chromium reads its pipe blocking.
func passed(rights []byte) ([]*os.File, error) {
	msgs, err := syscall.ParseSocketControlMessage(rights)
	if err != nil {
		return nil, err
	}
	var files []*os.File
	for i := range msgs {
		fds, err := syscall.ParseUnixRights(&msgs[i])
		if err != nil {
			return nil, err
		}
		for _, fd := range fds {
			if err := syscall.SetNonblock(fd, false); err != nil {
				return nil, err
			}
			files = append(files, os.NewFile(uintptr(fd), "passed"))
		}
	}
	if len(files) == 0 {
		return nil, errors.New("browserhost: a packet without a socket for its answer")
	}
	return files, nil
}

func profile(dir, name string) (string, error) {
	if name == "" || name != filepath.Base(name) || !filepath.IsLocal(name) || name == "." {
		return "", fmt.Errorf("%q names no profile", name)
	}
	return filepath.Join(dir, name), nil
}

// run runs one Chromium until it ends or the server closes its side of life.
func run(life *net.UnixConn, dir, binary string, req request, pipes []*os.File) {
	cmd, err := launch(dir, binary, req, pipes)
	for _, f := range pipes {
		f.Close()
	}
	sendAnswer(life, err)
	if err != nil {
		return
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	asked := make(chan struct{})
	go func() {
		_, _ = life.Read(make([]byte, 1))
		close(asked)
	}()
	select {
	case <-exited:
	case <-asked:
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-exited
	}
}

func launch(dir, binary string, req request, pipes []*os.File) (*exec.Cmd, error) {
	path, err := profile(dir, req.Profile)
	if err != nil {
		return nil, err
	}
	if err := Prepare(path); err != nil {
		return nil, err
	}
	cmd := exec.Command(binary, req.Args...)
	cmd.Dir = dir
	cmd.ExtraFiles = pipes
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, cmd.Start()
}
