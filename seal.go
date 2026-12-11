package taxstreem

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
)

// SealLogin seals a tax portal login with your shared secret (Settings, Security in the developer portal) for the
// encryptedPayload of a filing request: an NRS login {"email", "password"} or a LIRS login {"payerId", "password"}.
// AES-256-GCM with key SHA-256(sharedSecret), a random 12-byte IV and the shared secret as additional data, returned
// as Base64(IV + ciphertext + tag).
func SealLogin(sharedSecret string, login any) (string, error) {
	if sharedSecret == "" {
		return "", errors.New("taxstreem: sealing a login needs your shared secret")
	}
	plain, err := json.Marshal(login)
	if err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(sharedSecret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	iv := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, iv, plain, []byte(sharedSecret))
	return base64.StdEncoding.EncodeToString(append(iv, sealed...)), nil
}
