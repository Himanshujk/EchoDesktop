package ytdlp

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNetscape(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   []string // cookie lines expected, as name=value
	}{
		{"two cookies", "SID=abc; HSID=def", []string{"SID\tabc", "HSID\tdef"}},
		{"value keeps equals signs", "LOGIN_INFO=a=b==", []string{"LOGIN_INFO\ta=b=="}},
		{"skips parts without a name or equals", "junk; =novalue; SID=1", []string{"SID\t1"}},
		{"empty", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := netscape(tt.header)
			if !strings.HasPrefix(got, "# Netscape HTTP Cookie File\n") {
				t.Fatalf("missing header: %q", got)
			}
			lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(got, "# Netscape HTTP Cookie File\n")), "\n")
			if tt.want == nil {
				if len(lines) != 1 || lines[0] != "" {
					t.Fatalf("want no cookies, got %q", lines)
				}
				return
			}
			if len(lines) != len(tt.want) {
				t.Fatalf("got %d cookies %q, want %d", len(lines), lines, len(tt.want))
			}
			for i, line := range lines {
				if !strings.HasPrefix(line, ".youtube.com\tTRUE\t/\tTRUE\t") || !strings.HasSuffix(line, "\t"+tt.want[i]) {
					t.Errorf("line %d = %q, want suffix %q", i, line, tt.want[i])
				}
			}
		})
	}
}

func TestLastError(t *testing.T) {
	tests := []struct {
		name, output, want string
	}{
		{"none", "WARNING: x\nfine", ""},
		{"single", "ERROR: Video unavailable", "Video unavailable"},
		{"last one wins", "ERROR: first\nnoise\n  ERROR: second  \n", "second"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LastError(tt.output); got != tt.want {
				t.Errorf("LastError(%q) = %q, want %q", tt.output, got, tt.want)
			}
		})
	}
}

func TestDurationFromURL(t *testing.T) {
	tests := []struct {
		name, url string
		want      time.Duration
	}{
		{"has dur", "https://r.example/videoplayback?dur=215.5&x=1", 215500 * time.Millisecond},
		{"missing dur", "https://r.example/videoplayback?x=1", 0},
		{"garbage dur", "https://r.example/videoplayback?dur=abc", 0},
		{"unparseable url", "://bad", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := durationFromURL(tt.url); got != tt.want {
				t.Errorf("durationFromURL(%q) = %v, want %v", tt.url, got, tt.want)
			}
		})
	}
}

func TestCookieFileIsPrivateAndRemoved(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits")
	}
	file, remove, err := cookieFile("SID=abc")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
	remove()
	if _, err := os.Stat(filepath.Dir(file)); !os.IsNotExist(err) {
		t.Errorf("cookie directory still exists after remove: %v", err)
	}
}

// fakeYtDlp puts a yt-dlp stand-in first on PATH. Each run appends its arguments
// (one per line, then "--") to the returned log; the script then prints stdout and
// exits with code. A cookies file passed with --cookies is copied next to the log
// while it still exists.
func fakeYtDlp(t *testing.T, stdout string, code int) (argsLog, cookiesCopy string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script stand-in")
	}
	dir := t.TempDir()
	argsLog = filepath.Join(dir, "args.log")
	cookiesCopy = filepath.Join(dir, "cookies.copy")
	script := `#!/bin/sh
prev=""
for a in "$@"; do
  printf '%s\n' "$a" >> "` + argsLog + `"
  if [ "$prev" = "--cookies" ]; then cp "$a" "` + cookiesCopy + `"; fi
  prev="$a"
done
printf -- '--\n' >> "` + argsLog + `"
if [ ` + itoa(code) + ` -ne 0 ]; then echo "ERROR: Video unavailable" >&2; fi
printf '%s\n' '` + stdout + `'
exit ` + itoa(code) + `
`
	if err := os.WriteFile(filepath.Join(dir, "yt-dlp"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
	return argsLog, cookiesCopy
}

func itoa(n int) string { return string(rune('0' + n)) }

func runs(t *testing.T, argsLog string) [][]string {
	t.Helper()
	data, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	var all [][]string
	var cur []string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "--" {
			all = append(all, cur)
			cur = nil
			continue
		}
		cur = append(cur, line)
	}
	return all
}

func TestResolveReturnsStreamURLAndDuration(t *testing.T) {
	argsLog, _ := fakeYtDlp(t, "https://r.example/videoplayback?dur=200", 0)

	got, total, run, err := Resolve(context.Background(), "dQw4w9WgXcQ", "")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://r.example/videoplayback?dur=200" || total != 200*time.Second {
		t.Errorf("got %q, %v", got, total)
	}
	if len(run.Args) == 0 {
		t.Error("Run.Args is empty")
	}
	calls := runs(t, argsLog)
	if len(calls) != 1 {
		t.Fatalf("yt-dlp ran %d times, want 1 (the js-less attempt succeeded)", len(calls))
	}
	if last := calls[0][len(calls[0])-1]; last != "https://music.youtube.com/watch?v=dQw4w9WgXcQ" {
		t.Errorf("last arg = %q, want the watch URL", last)
	}
}

func TestResolveKeepsHostileIDsOutOfOptionPosition(t *testing.T) {
	ids := []string{"--exec=touch /tmp/pwned", "-o /etc/passwd", "a b&list=PL1", "x\n--cookies=/etc/passwd"}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			argsLog, _ := fakeYtDlp(t, "https://r.example/v", 0)
			if _, _, _, err := Resolve(context.Background(), id, ""); err != nil {
				t.Fatal(err)
			}
			args := runs(t, argsLog)[0]
			for _, a := range args {
				if strings.HasPrefix(a, "--exec") || a == "-o /etc/passwd" || a == "--cookies=/etc/passwd" {
					t.Fatalf("ID leaked into an option: %q in %q", a, args)
				}
			}
			if last := args[len(args)-1]; !strings.HasPrefix(last, "https://music.youtube.com/watch?v=") || strings.ContainsAny(last, " \n") {
				t.Errorf("last arg = %q, want one escaped watch URL", last)
			}
		})
	}
}

func TestResolveWithCookieUsesTemporaryCookieFile(t *testing.T) {
	argsLog, cookiesCopy := fakeYtDlp(t, "https://r.example/v", 0)

	if _, _, _, err := Resolve(context.Background(), "dQw4w9WgXcQ", "SID=abc; HSID=def"); err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(cookiesCopy)
	if err != nil {
		t.Fatalf("yt-dlp never saw a cookies file: %v", err)
	}
	if !strings.Contains(string(copied), "\tSID\tabc\n") || !strings.Contains(string(copied), "\tHSID\tdef\n") {
		t.Errorf("cookies file = %q", copied)
	}
	args := runs(t, argsLog)[0]
	var file string
	for i, a := range args {
		if a == "--cookies" {
			file = args[i+1]
		}
	}
	if file == "" {
		t.Fatalf("no --cookies in %q", args)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("cookies file %s still exists after Resolve: %v", file, err)
	}
}

func TestResolveReportsYtDlpError(t *testing.T) {
	argsLog, _ := fakeYtDlp(t, "", 1)

	_, _, _, err := Resolve(context.Background(), "dQw4w9WgXcQ", "")
	if err == nil || !strings.Contains(err.Error(), "Video unavailable") {
		t.Fatalf("err = %v, want the yt-dlp reason", err)
	}
	if n := len(runs(t, argsLog)); n != 2 {
		t.Errorf("yt-dlp ran %d times, want 2 (js-less then solver)", n)
	}
}

func TestResolveWithoutToolReturnsErrMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, _, _, err := Resolve(context.Background(), "dQw4w9WgXcQ", ""); err != ErrMissing {
		t.Fatalf("err = %v, want ErrMissing", err)
	}
}
