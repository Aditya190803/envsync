package envsync

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var trickyValues = []string{
	"plain",
	"",
	"with space",
	`$(touch /tmp/envsync-pwned)`,
	"`id`",
	`$HOME`,
	`back\slash`,
	`it's`,
	`"double"`,
	"multi\nline",
	"#hash",
	"a=b",
	"tab\there",
}

func TestShellQuoteSurvivesShell(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	for _, v := range trickyValues {
		out, err := exec.Command(sh, "-c", "printf %s "+shellQuote(v)).Output()
		if err != nil {
			t.Fatalf("sh failed for %q: %v", v, err)
		}
		if string(out) != v {
			t.Fatalf("shellQuote(%q) round trip got %q", v, string(out))
		}
	}
}

func TestDotenvValueRoundTrip(t *testing.T) {
	for _, v := range trickyValues {
		got := parseDotenvValue(dotenvValue(v))
		if got != v {
			t.Fatalf("dotenv round trip for %q got %q (encoded %q)", v, got, dotenvValue(v))
		}
	}
}

func TestIsValidEnvKey(t *testing.T) {
	for _, k := range []string{"A", "_A", "API_KEY_2", "lower"} {
		if !isValidEnvKey(k) {
			t.Fatalf("expected %q to be valid", k)
		}
	}
	for _, k := range []string{"", "1A", "A-B", "A B", "A;rm -rf ~", "A=B", "export X"} {
		if isValidEnvKey(k) {
			t.Fatalf("expected %q to be invalid", k)
		}
	}
}

func newDotenvTestApp(t *testing.T) (*App, *bytes.Buffer, string) {
	t.Helper()
	tmp := t.TempDir()
	cwd := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	stdout := &bytes.Buffer{}
	app := &App{
		ConfigDir:  filepath.Join(tmp, "cfg"),
		StatePath:  filepath.Join(tmp, "cfg", "state.json"),
		RemotePath: filepath.Join(tmp, "cfg", "remote.json"),
		CWD:        cwd,
		Stdin:      strings.NewReader(""),
		Stdout:     stdout,
		Stderr:     &bytes.Buffer{},
		Now:        func() time.Time { return time.Unix(0, 0).UTC() },
	}
	if err := app.Init(); err != nil {
		t.Fatalf("init: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	t.Setenv("ENVSYNC_RECOVERY_PHRASE", lines[len(lines)-1])
	if err := app.ProjectCreate("api"); err != nil {
		t.Fatalf("project create: %v", err)
	}
	if err := app.ProjectUse("api"); err != nil {
		t.Fatalf("project use: %v", err)
	}
	return app, stdout, tmp
}

func TestLoadOutputIsSafeToEval(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	app, stdout, tmp := newDotenvTestApp(t)
	marker := filepath.Join(tmp, "pwned")
	payload := "$(touch " + marker + ")`touch " + marker + "`"
	if err := app.Set("PAYLOAD", payload, ""); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := app.Set("QUOTE", `it's "x" $HOME`, ""); err != nil {
		t.Fatalf("set: %v", err)
	}
	stdout.Reset()
	if err := app.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	script := stdout.String() + `printf '%s|%s' "$PAYLOAD" "$QUOTE"`
	out, err := exec.Command(sh, "-c", script).Output()
	if err != nil {
		t.Fatalf("eval load output: %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("eval of load output executed a command embedded in a secret value")
	}
	want := payload + "|" + `it's "x" $HOME`
	if string(out) != want {
		t.Fatalf("eval got %q, want %q", string(out), want)
	}
}

func TestSetRejectsInvalidKeyName(t *testing.T) {
	app, _, _ := newDotenvTestApp(t)
	if err := app.Set("FOO;touch x", "v", ""); err == nil {
		t.Fatal("expected invalid key name to be rejected")
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	app, stdout, tmp := newDotenvTestApp(t)
	want := map[string]string{}
	for i, v := range trickyValues {
		if v == "" {
			continue
		}
		k := "K" + string(rune('A'+i))
		want[k] = v
		if err := app.Set(k, v, ""); err != nil {
			t.Fatalf("set %s: %v", k, err)
		}
	}
	file := filepath.Join(tmp, "out.env")
	if err := app.ExportEnv(file); err != nil {
		t.Fatalf("export: %v", err)
	}
	for k := range want {
		if err := app.Delete(k); err != nil {
			t.Fatalf("delete: %v", err)
		}
	}
	if err := app.ImportEnv(file); err != nil {
		t.Fatalf("import: %v", err)
	}
	for k, v := range want {
		stdout.Reset()
		if err := app.Get(k); err != nil {
			t.Fatalf("get %s: %v", k, err)
		}
		got := strings.TrimSuffix(stdout.String(), "\n")
		if got != v {
			t.Fatalf("%s: got %q want %q", k, got, v)
		}
	}
}

func TestImportAcceptsExportPrefix(t *testing.T) {
	app, stdout, tmp := newDotenvTestApp(t)
	file := filepath.Join(tmp, "in.env")
	if err := os.WriteFile(file, []byte("export TOKEN='abc def'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := app.ImportEnv(file); err != nil {
		t.Fatalf("import: %v", err)
	}
	stdout.Reset()
	if err := app.Get("TOKEN"); err != nil {
		t.Fatalf("get: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "abc def" {
		t.Fatalf("got %q", got)
	}
}
