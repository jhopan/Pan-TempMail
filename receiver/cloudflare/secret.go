package cloudflare

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

const secretPrefix = "v1:"

// secretKeys mengembalikan kunci enkripsi token Cloudflare berurutan: SECRET_KEY lebih dulu
// (kunci khusus data), lalu JWT_SECRET sebagai cadangan supaya token yang disegel sebelum
// SECRET_KEY ada tetap bisa dibuka.
func secretKeys() ([][]byte, error) {
	sources := []string{strings.TrimSpace(os.Getenv("SECRET_KEY")), strings.TrimSpace(os.Getenv("JWT_SECRET"))}
	keys := make([][]byte, 0, len(sources))
	for _, source := range sources {
		if source == "" {
			continue
		}
		sum := sha256.Sum256([]byte("tempmail:cf:" + source))
		keys = append(keys, sum[:])
	}
	if len(keys) == 0 {
		return nil, errors.New("cloudflare: SECRET_KEY atau JWT_SECRET belum diset")
	}
	return keys, nil
}

func secretKey() ([]byte, error) {
	keys, err := secretKeys()
	if err != nil {
		return nil, err
	}
	return keys[0], nil
}

func secretGCM() (cipher.AEAD, error) {
	key, err := secretKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func SealSecret(plain string) (string, error) {
	gcm, err := secretGCM()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return secretPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// OpenSecret returns legacy unsealed values unchanged so imported state keeps working.
func OpenSecret(sealed string) (string, error) {
	if !strings.HasPrefix(sealed, secretPrefix) {
		return sealed, nil
	}
	keys, err := secretKeys()
	if err != nil {
		return "", err
	}
	blob, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, secretPrefix))
	if err != nil {
		return "", errors.New("cloudflare: sealed secret is not valid base64")
	}
	var lastErr error
	for _, key := range keys {
		block, blockErr := aes.NewCipher(key)
		if blockErr != nil {
			lastErr = blockErr
			continue
		}
		gcm, gcmErr := cipher.NewGCM(block)
		if gcmErr != nil {
			lastErr = gcmErr
			continue
		}
		if len(blob) < gcm.NonceSize() {
			lastErr = errors.New("cloudflare: sealed secret is truncated")
			continue
		}
		plain, openErr := gcm.Open(nil, blob[:gcm.NonceSize()], blob[gcm.NonceSize():], nil)
		if openErr == nil {
			return string(plain), nil
		}
		lastErr = openErr
	}
	return "", fmt.Errorf("cloudflare: tidak ada kunci yang cocok untuk membuka secret (%w)", lastErr)
}
