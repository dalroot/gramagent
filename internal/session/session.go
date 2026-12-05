// Package session provides MTProto session persistence.
//
// The session file holds the authorization key for the Telegram account.
// It is stored with 0600 permissions, next to the other GramAgent state.
// With GRAMAGENT_SESSION_PASSPHRASE set, the stored bytes are
// additionally encrypted at rest (AES-256-GCM, scrypt key derivation);
// without it the file is plain JSON, as before.
package session

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"

	gotsession "github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"golang.org/x/crypto/scrypt"
)

// NewFileStorage returns a session storage backed by path, creating the
// parent directory (0700) if needed. The session file itself is written
// with 0600 permissions by gotd's FileStorage.
func NewFileStorage(path string) (telegram.SessionStorage, error) {
	return NewFileStorageWithPassphrase(path, "")
}

// NewFileStorageWithPassphrase is NewFileStorage, but when passphrase
// is non-empty the stored session bytes are encrypted at rest
// (AES-256-GCM; see EncryptedStorage). An existing plaintext session
// is read as-is and encrypted on the next store, so enabling
// encryption never breaks an existing login. Removing the passphrase
// afterwards makes an encrypted session unreadable — keep the
// passphrase safe and stable.
func NewFileStorageWithPassphrase(path, passphrase string) (telegram.SessionStorage, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	inner := &gotsession.FileStorage{Path: path}
	if passphrase == "" {
		return inner, nil
	}
	return NewEncryptedStorage(inner, passphrase), nil
}

// EncryptedStorage wraps a SessionStorage and encrypts the stored
// session bytes with AES-256-GCM. Format on disk:
//
//	"GAES1" + salt(16 bytes) + nonce(12 bytes) + ciphertext
//
// The key is scrypt(passphrase, salt, N=32768, r=8, p=1, keyLen=32).
// A file without the magic is treated as plaintext (backward
// compatible: a pre-encryption session keeps working and is encrypted
// on the next store).
type EncryptedStorage struct {
	inner      telegram.SessionStorage
	passphrase string
}

// NewEncryptedStorage wraps inner with AES-256-GCM encryption keyed by
// passphrase.
func NewEncryptedStorage(inner telegram.SessionStorage, passphrase string) *EncryptedStorage {
	return &EncryptedStorage{inner: inner, passphrase: passphrase}
}

// magic is the file prefix marking an encrypted session.
var magic = []byte("GAES1")

// LoadSession loads and decrypts the session. A missing file returns
// gotsession.ErrNotFound; an encrypted file without a passphrase (or
// with the wrong one) returns an error.
func (s *EncryptedStorage) LoadSession(ctx context.Context) ([]byte, error) {
	data, err := s.inner.LoadSession(ctx)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(data, magic) {
		return data, nil // plaintext session, pre-encryption
	}
	rest := data[len(magic):]
	if len(rest) < 16+12 {
		return nil, fmt.Errorf("encrypted session file is truncated")
	}
	salt, nonce, ct := rest[:16], rest[16:28], rest[28:]
	key, err := scrypt.Key([]byte(s.passphrase), salt, 32768, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot decrypt session (wrong GRAMAGENT_SESSION_PASSPHRASE?): %w", err)
	}
	return plain, nil
}

// StoreSession encrypts and stores the session.
func (s *EncryptedStorage) StoreSession(ctx context.Context, data []byte) error {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	key, err := scrypt.Key([]byte(s.passphrase), salt, 32768, 8, 1, 32)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	ct := gcm.Seal(nil, nonce, data, nil)
	out := make([]byte, 0, len(magic)+len(salt)+len(nonce)+len(ct))
	out = append(out, magic...)
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, ct...)
	return s.inner.StoreSession(ctx, out)
}

// Exists reports whether a session file is present at path.
func Exists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
