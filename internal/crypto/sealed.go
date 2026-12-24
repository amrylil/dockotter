package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"

	"golang.org/x/crypto/argon2"
)

// sealedHeader starts every sealed file. Its number changes if the format or the cost below does.
const sealedHeader = "DOCKOTTER-SEALED-1\n"

const (
	sealedSaltSize = 16
	argonTime      = 3
	argonMemoryKiB = 64 * 1024
	argonThreads   = 4
)

var (
	// ErrNotSealed indicates data that Seal did not make.
	ErrNotSealed = errors.New("not a sealed file")
	// ErrWrongPassword indicates a wrong password, or data that was changed since.
	ErrWrongPassword = errors.New("wrong password or damaged file")
)

// Seal encrypts plaintext with a password. The result is the header, a salt, a nonce, and the
// AES-256-GCM ciphertext, whose key comes from the password through Argon2id.
func Seal(plaintext []byte, password string) ([]byte, error) {
	prefix := make([]byte, len(sealedHeader)+sealedSaltSize)
	salt := prefix[copy(prefix, sealedHeader):]
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	gcm, err := passwordCipher(password, salt)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(prefix)+len(nonce)+len(plaintext)+gcm.Overhead())
	out = append(append(out, prefix...), nonce...)
	return gcm.Seal(out, nonce, plaintext, prefix), nil
}

// Open returns the plaintext of data made by Seal. It fails with ErrNotSealed or ErrWrongPassword.
func Open(sealed []byte, password string) ([]byte, error) {
	if !bytes.HasPrefix(sealed, []byte(sealedHeader)) {
		return nil, ErrNotSealed
	}
	prefixSize := len(sealedHeader) + sealedSaltSize
	if len(sealed) < prefixSize {
		return nil, ErrWrongPassword
	}
	prefix, rest := sealed[:prefixSize], sealed[prefixSize:]
	gcm, err := passwordCipher(password, prefix[len(sealedHeader):])
	if err != nil {
		return nil, err
	}
	if len(rest) < gcm.NonceSize() {
		return nil, ErrWrongPassword
	}
	plaintext, err := gcm.Open(nil, rest[:gcm.NonceSize()], rest[gcm.NonceSize():], prefix)
	if err != nil {
		return nil, ErrWrongPassword
	}
	return plaintext, nil
}

func passwordCipher(password string, salt []byte) (cipher.AEAD, error) {
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, keySize)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
