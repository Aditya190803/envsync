package envsync

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"

	"golang.org/x/crypto/argon2"
)

func deriveKey(phrase string, salt []byte) []byte {
	return argon2.IDKey([]byte(phrase), salt, 1, 64*1024, 4, 32)
}

func keyCheck(key []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte("envsync-key-check"))
	return h.Sum(nil)
}

func encrypt(key []byte, plaintext string) ([]byte, []byte, string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, "", err
	}
	ct := gcm.Seal(nil, nonce, []byte(plaintext), nil)
	return ct, nonce, plainHash(key, plaintext), nil
}

// plainHash is the change-detection fingerprint stored next to each
// ciphertext and synced to the remote. It is keyed with the vault key so
// the remote cannot confirm guesses of a secret's value (an unkeyed SHA-256
// of e.g. a short password or "true" is trivially reversible) or see that
// two keys hold the same value across vaults.
func plainHash(key []byte, plaintext string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte("envsync-plain-hash\x00"))
	h.Write([]byte(plaintext))
	return hex.EncodeToString(h.Sum(nil))
}

func decrypt(key []byte, v SecretVersion) (string, error) {
	nonce, err := base64.StdEncoding.DecodeString(v.NonceB64)
	if err != nil {
		return "", err
	}
	ct, err := base64.StdEncoding.DecodeString(v.CipherB64)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func generatePhrase(words int) (string, error) {
	parts := make([]string, words)
	for i := 0; i < words; i++ {
		idx, err := randomWordIndex(len(bip39WordList))
		if err != nil {
			return "", err
		}
		parts[i] = bip39WordList[idx]
	}
	return strings.Join(parts, " "), nil
}

func randomWordIndex(max int) (int, error) {
	if max <= 0 {
		return 0, errors.New("invalid word list")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}
