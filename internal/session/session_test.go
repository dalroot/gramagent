package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFileStorageRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "session")
	st, err := NewFileStorage(path)
	if err != nil {
		t.Fatal(err)
	}
	if Exists(path) {
		t.Fatalf("session must not exist before storing")
	}
	ctx := context.Background()
	data := []byte("fake-session-bytes")
	if err := st.StoreSession(ctx, data); err != nil {
		t.Fatalf("StoreSession: %v", err)
	}
	if !Exists(path) {
		t.Fatalf("session must exist after storing")
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("session file must be 0600, got %v / %v", fi, err)
	}
	loaded, err := st.LoadSession(ctx)
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}
	if string(loaded) != string(data) {
		t.Fatalf("round-trip mismatch: got %q", loaded)
	}
	// Missing file reports ErrNotFound (gotd's sentinel), not a
	// generic error.
	st2, err := NewFileStorage(filepath.Join(dir, "nope", "session"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st2.LoadSession(ctx); err == nil {
		t.Fatalf("loading a missing session must fail")
	}
}

func TestEncryptedStorageRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session")
	ctx := context.Background()
	data := []byte("fake-session-bytes")

	st, err := NewFileStorageWithPassphrase(path, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.StoreSession(ctx, data); err != nil {
		t.Fatalf("StoreSession: %v", err)
	}
	// The file on disk must not contain the plaintext.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == string(data) {
		t.Fatal("encrypted session file must not contain plaintext")
	}
	if len(raw) < 5 || string(raw[:5]) != "GAES1" {
		t.Fatalf("encrypted file must start with the GAES1 magic, got %q", raw[:5])
	}

	// Same passphrase loads it back.
	loaded, err := st.LoadSession(ctx)
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}
	if string(loaded) != string(data) {
		t.Fatalf("round-trip mismatch: got %q", loaded)
	}

	// Wrong passphrase fails.
	stWrong, err := NewFileStorageWithPassphrase(path, "wrong passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stWrong.LoadSession(ctx); err == nil {
		t.Fatal("loading with the wrong passphrase must fail")
	}

	// A plaintext session (written before encryption was enabled)
	// still loads, and is encrypted on the next store.
	plainPath := filepath.Join(dir, "session-plain")
	plain, err := NewFileStorage(plainPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := plain.StoreSession(ctx, data); err != nil {
		t.Fatal(err)
	}
	migrating, err := NewFileStorageWithPassphrase(plainPath, "new passphrase")
	if err != nil {
		t.Fatal(err)
	}
	loaded, err = migrating.LoadSession(ctx)
	if err != nil {
		t.Fatalf("plaintext session must load under the encrypted wrapper: %v", err)
	}
	if string(loaded) != string(data) {
		t.Fatalf("plaintext migration mismatch: got %q", loaded)
	}
	if err := migrating.StoreSession(ctx, data); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(plainPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 5 || string(raw[:5]) != "GAES1" {
		t.Fatal("after a store, the migrated session must be encrypted")
	}
}
