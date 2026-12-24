package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Time-based codes of RFC 6238, with the only parameters that every authenticator app supports:
// SHA-1, 6 digits, 30 seconds.
const (
	totpDigits = 6
	totpPeriod = 30
	totpSkew   = 1 // steps that the clock of the phone may be off
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// randomBase32 returns n random bytes as text.
func randomBase32(n int) (string, error) {
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate random bytes: %w", err)
	}
	return base32NoPad.EncodeToString(raw), nil
}

func totpCode(key []byte, step int64) string {
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0xf
	value := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, value%1_000_000)
}

// matchTOTP returns the time step that code belongs to, if it is valid around now.
func matchTOTP(secret, code string, now time.Time) (int64, bool, error) {
	key, err := base32NoPad.DecodeString(secret)
	if err != nil {
		return 0, false, fmt.Errorf("decode two-factor secret: %w", err)
	}
	current := now.Unix() / totpPeriod
	for step := current - totpSkew; step <= current+totpSkew; step++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(key, step)), []byte(code)) == 1 {
			return step, true, nil
		}
	}
	return 0, false, nil
}

// totpURI is what the QR code for authenticator apps holds.
func totpURI(secret, account string) string {
	const issuer = "Dockotter"
	return "otpauth://totp/" + issuer + ":" + url.PathEscape(account) + "?secret=" + secret + "&issuer=" + issuer
}

// cleanCode removes what people and apps add to make codes readable.
func cleanCode(code string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code)))
}

func isTOTPCode(code string) bool {
	return len(code) == totpDigits && strings.Trim(code, "0123456789") == ""
}
