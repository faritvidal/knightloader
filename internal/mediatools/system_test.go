package mediatools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/extract"
)

func useSystem(t *testing.T) {
	t.Helper()
	UseSystem(true)
	t.Cleanup(func() { UseSystem(false) })
}

// plainFile puts a file at path that is only ever looked up, never run.
func plainFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("program"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestTheSystemsYtdlpOutranksTheFetchedAndTheBundledOne(t *testing.T) {
	program := isolate(t)
	data := t.TempDir()
	fakeYtdlp(t, BinaryPath(data))
	if err := writeRecord(recordPath(data), ManagedRecord{Tag: "2026.09.01", Version: "2026.09.01"}); err != nil {
		t.Fatal(err)
	}
	fakeYtdlp(t, filepath.Join(program, binaryName()))
	want := onPath(t)
	useSystem(t)

	if path, source, _ := ResolveYtdlp(data); path != want || source != SourcePath {
		t.Fatalf("got %q from %q, want %q from PATH", path, source, want)
	}
	if st := NewProber(data).Read(); !st.System || st.Managed != nil || st.Shadowed != nil {
		t.Fatalf("status %+v, want the system's programs and nothing said about the fetched copy", st)
	}
}

func TestAYtdlpNamedOutrightStillWinsOverTheSystems(t *testing.T) {
	isolate(t)
	onPath(t)
	t.Setenv("KL_YTDLP", "/opt/yt-dlp")
	useSystem(t)

	if path, source, _ := ResolveYtdlp(t.TempDir()); path != "/opt/yt-dlp" || source != SourceEnv {
		t.Fatalf("got %q from %q, want the one in KL_YTDLP", path, source)
	}
}

func TestFetchedFFmpegAndDenoStayUnusedWithTheSystemsPrograms(t *testing.T) {
	isolate(t)
	data := t.TempDir()
	plainFile(t, FFmpegPath(data))
	plainFile(t, FFprobePath(data))
	plainFile(t, DenoPath(data))
	useSystem(t)

	if ff := ResolveFFmpeg(data); ff.FFmpegSource != SourceNone || ff.FFprobeSource != SourceNone {
		t.Errorf("ffmpeg from %q, ffprobe from %q, want none", ff.FFmpegSource, ff.FFprobeSource)
	}
	if path, source := ResolveDeno(data); source != SourceNone {
		t.Errorf("deno %q from %q, want none", path, source)
	}
}

func TestAMissingSystemProgramIsNamed(t *testing.T) {
	isolate(t)
	t.Setenv("KL_UNRAR", "")
	useSystem(t)

	st := NewProber(t.TempDir()).Read()
	for name, tool := range map[string]Tool{"yt-dlp": st.Ytdlp, "ffmpeg": st.FFmpeg, "deno": st.Deno, "unrar": st.Unrar} {
		if tool.Found || !strings.Contains(tool.Detail, name) || !strings.Contains(tool.Detail, "PATH") || strings.Contains(tool.Detail, "fetched") {
			t.Errorf("%s: %+v, want it missing from PATH by name", name, tool)
		}
	}
}

func TestUnrarComesFromPATHWithTheSystemsPrograms(t *testing.T) {
	isolate(t)
	t.Setenv("KL_UNRAR", "")
	useSystem(t)
	if extract.UnrarSource() != string(SourceNone) {
		t.Fatalf("UnRAR from %q on an empty PATH", extract.UnrarSource())
	}
	dir := t.TempDir()
	for _, name := range []string{"unrar", "UnRAR.exe"} {
		plainFile(t, filepath.Join(dir, name))
	}
	t.Setenv("PATH", dir)
	if extract.UnrarSource() != string(SourcePath) || filepath.Dir(extract.UnrarPath()) != dir {
		t.Fatalf("UnRAR %q from %q, want the one on PATH", extract.UnrarPath(), extract.UnrarSource())
	}
}
