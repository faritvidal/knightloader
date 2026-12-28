package nowindow

// A batch file is run by cmd.exe, which reads the command line it is given the
// way a shell would. "a&b" is two commands to it and %PATH% is expanded, and
// the quoting the Go runtime does is for an ordinary program's argument parser,
// not for cmd.exe (https://flatt.tech/research/posts/batbadbut-you-cant-securely-execute-commands-on-windows/).
// So a batch file is given to cmd.exe directly, with a command line quoted for
// cmd.exe, following what Rust's standard library does since CVE-2024-24576
// and CVE-2024-43402.

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// quoteBatch hands cmd to cmd.exe when it starts a batch file, as a yt-dlp of
// the owner's own can be one.
func quoteBatch(cmd *exec.Cmd) {
	if cmd.Err != nil {
		return
	}
	// Windows drops dots and spaces from the end of a file name, so the
	// extension is read off the name it resolves the path to.
	script, err := windows.FullPath(cmd.Path)
	if err == nil && IsBatchFile(script) {
		err = ThroughCmd(cmd, script)
	}
	cmd.Err = err
}

// IsBatchFile reports whether Windows runs path through cmd.exe.
func IsBatchFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".bat" || ext == ".cmd"
}

// ThroughCmd makes cmd start cmd.exe with script and the arguments cmd holds
// as one command line of its own making. The arguments in cmd.Args are ignored
// once SysProcAttr.CmdLine is set.
func ThroughCmd(cmd *exec.Cmd, script string) error {
	line, err := batchCommandLine(script, cmd.Args[1:])
	if err != nil {
		return err
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd.Path = filepath.Join(system, "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	return nil
}

// batchCommandLine is the command line cmd.exe runs script from. /c strips one
// pair of quotes from what follows it, hence the pair around everything. /d
// skips the AutoRun commands in the registry, /e:ON is what %cd:~,% below
// needs, and /v:OFF keeps an exclamation mark plain.
//
// A line break cannot be passed: cmd.exe ends the command there, and the rest
// of the argument would run as a command of its own.
func batchCommandLine(script string, args []string) (string, error) {
	var b strings.Builder
	b.WriteString(`cmd.exe /d /e:ON /v:OFF /c ""`)
	b.WriteString(script)
	b.WriteByte('"')
	for _, a := range args {
		if strings.ContainsAny(a, "\r\n") {
			return "", errors.New("a batch file cannot be given an argument with a line break in it")
		}
		b.WriteByte(' ')
		writeBatchArg(&b, a)
	}
	b.WriteByte('"')
	return b.String(), nil
}

// writeBatchArg writes one argument so that cmd.exe hands it on as text.
//
// Inside quotes cmd.exe leaves & | < > ^ ( ) alone, so anything but a plain
// word is quoted. A quote in the argument is doubled, which ends the quoting
// and starts it again at once. A percent sign is written as %%cd:~,%: the
// second half is an empty slice of a variable that always exists, so the sign
// stays and no %name% can form around it. Backslashes before a quote are
// doubled for the program the batch file may pass the argument on to, and a
// trailing backslash is quoted so it cannot swallow the closing quote in a
// batch file that writes "%~1".
func writeBatchArg(b *strings.Builder, a string) {
	quote := a == "" || strings.HasSuffix(a, `\`) || strings.IndexFunc(a, notPlain) >= 0
	if quote {
		b.WriteByte('"')
	}
	slashes := 0
	for i := 0; i < len(a); i++ {
		c := a[i]
		switch c {
		case '\\':
			slashes++
			b.WriteByte(c)
			continue
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes))
			b.WriteByte('"')
		case '%':
			b.WriteString("%%cd:~,")
		}
		slashes = 0
		b.WriteByte(c)
	}
	if quote {
		b.WriteString(strings.Repeat(`\`, slashes))
		b.WriteByte('"')
	}
}

// notPlain reports whether a character needs quotes around it for cmd.exe.
// Letters, digits and a few signs of paths and flags do not; everything else,
// every character outside ASCII included, is quoted.
func notPlain(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return false
	default:
		return !strings.ContainsRune(`#$*+-./:?@\_`, r)
	}
}
