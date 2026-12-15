package envsync

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPRemoteDoesNotSendCloudSessionToken(t *testing.T) {
	var gotAuth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = append(gotAuth, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":1,"revision":0,"projects":{}}`))
	}))
	defer srv.Close()

	tmp := t.TempDir()
	app := &App{
		ConfigDir:   filepath.Join(tmp, "cfg"),
		SessionPath: filepath.Join(tmp, "cfg", "session.json"),
		RemoteMode:  "http",
		RemoteURL:   srv.URL,
		Stderr:      &bytes.Buffer{},
	}
	t.Setenv("ENVSYNC_SESSION_SERVICE", "envsync-test-no-such-session-"+t.Name())
	if err := app.saveCloudSession(&cloudSession{AccessToken: "cloud-secret-token", BaseURL: "https://envsync.example.com"}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	defer func() { _ = app.clearSessionKeychain() }()

	if _, err := app.loadRemoteStore(); err != nil {
		t.Fatalf("load remote: %v", err)
	}
	for _, h := range gotAuth {
		if strings.Contains(h, "cloud-secret-token") {
			t.Fatal("cloud session token was sent to the self-hosted HTTP remote")
		}
	}

	// Pointing ENVSYNC_REMOTE_URL at the cloud the session belongs to still
	// works without ENVSYNC_REMOTE_TOKEN.
	if err := app.saveCloudSession(&cloudSession{AccessToken: "cloud-secret-token", BaseURL: srv.URL}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	gotAuth = nil
	if _, err := app.loadRemoteStore(); err != nil {
		t.Fatalf("load remote: %v", err)
	}
	if len(gotAuth) == 0 || gotAuth[0] != "Bearer cloud-secret-token" {
		t.Fatalf("expected the session token for its own origin, got %v", gotAuth)
	}

	app.RemoteToken = "self-host-token"
	gotAuth = nil
	if _, err := app.loadRemoteStore(); err != nil {
		t.Fatalf("load remote: %v", err)
	}
	if len(gotAuth) == 0 || gotAuth[0] != "Bearer self-host-token" {
		t.Fatalf("expected the configured remote token, got %v", gotAuth)
	}
}

func TestPlainHashIsKeyedNotBareSHA256(t *testing.T) {
	key1 := []byte("01234567890123456789012345678901")
	key2 := []byte("abcdefghijabcdefghijabcdefghij12")
	_, _, h1, err := encrypt(key1, "hunter2")
	if err != nil {
		t.Fatal(err)
	}
	bare := sha256.Sum256([]byte("hunter2"))
	if h1 == hex.EncodeToString(bare[:]) {
		t.Fatal("plain_hash is an unkeyed SHA-256 of the secret")
	}
	_, _, again, _ := encrypt(key1, "hunter2")
	if again != h1 {
		t.Fatal("plain_hash must be stable for the same key and value (used by diff)")
	}
	_, _, other, _ := encrypt(key2, "hunter2")
	if other == h1 {
		t.Fatal("plain_hash must differ across vault keys")
	}
}

func TestInsecureRemoteURLWarning(t *testing.T) {
	stderr := &bytes.Buffer{}
	app := &App{RemoteURL: "http://example.com", RemoteToken: "t", Stderr: stderr}
	app.warnInsecureRemoteURL()
	app.warnInsecureRemoteURL()
	if strings.Count(stderr.String(), "plain http") != 1 {
		t.Fatalf("expected one warning, got %q", stderr.String())
	}
	stderr.Reset()
	(&App{RemoteURL: "http://127.0.0.1:8080", RemoteToken: "t", Stderr: stderr}).warnInsecureRemoteURL()
	(&App{RemoteURL: "https://example.com", RemoteToken: "t", Stderr: stderr}).warnInsecureRemoteURL()
	if stderr.Len() != 0 {
		t.Fatalf("unexpected warning: %q", stderr.String())
	}
}
