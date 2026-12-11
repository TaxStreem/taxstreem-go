package taxstreem

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"strings"
)

// VerifyWebhook reports whether signature (the X-Webhook-Signature header) is the HMAC-SHA512, in hex, of the raw
// request body keyed with your webhook secret. Pass the body exactly as received, before any JSON parsing.
func VerifyWebhook(rawBody []byte, signature, secret string) bool {
	if signature == "" || secret == "" {
		return false
	}
	given, err := hex.DecodeString(strings.TrimSpace(signature))
	if err != nil {
		return false
	}
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(rawBody)
	return hmac.Equal(given, mac.Sum(nil))
}
