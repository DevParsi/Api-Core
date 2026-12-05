package v2

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DevParsi/bundle-kit/noapay/v2"
)

// Signing headers and limits defined by API v2.
const (
	HeaderTimestamp = "X-Starbot-Timestamp"
	HeaderNonce     = "X-Starbot-Nonce"
	HeaderSignature = "X-Starbot-Request-Signature"

	// SignatureWindow is the accepted clock skew for signed requests.
	SignatureWindow = 300 * time.Second
)

var (
	noncePattern     = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)
	timestampPattern = regexp.MustCompile(`^\d{10}$`)
	signaturePattern = regexp.MustCompile(`^v1=([a-f0-9]{64})$`)

	// ErrInvalidNonce is returned for a nonce outside the allowed shape.
	ErrInvalidNonce = errors.New("noapay/v2: invalid nonce")
	// ErrInvalidTimestamp is returned for a missing or stale timestamp.
	ErrInvalidTimestamp = errors.New("noapay/v2: invalid or stale timestamp")
	// ErrInvalidSignature is returned when a request signature does not match.
	ErrInvalidSignature = errors.New("noapay/v2: request signature mismatch")
)

// SHA256Hex returns the lowercase hex SHA-256 of b. An empty body hashes to
// e3b0c442…b855 as the API expects.
func SHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// CanonicalString builds the exact string that API v2 signs:
//
//	timestamp + "\n" + nonce + "\n" + METHOD + "\n" + pathWithQuery + "\n" + sha256hex(body)
//
// pathWithQuery starts with /api/v2 and includes the query exactly as sent.
func CanonicalString(timestamp, nonce, method, pathWithQuery, bodySHA256Hex string) string {
	return timestamp + "\n" + nonce + "\n" + strings.ToUpper(method) + "\n" + pathWithQuery + "\n" + bodySHA256Hex
}

// Signer signs API v2 requests with the key's webhook secret. It implements
// [noapay.Signer] and is safe for concurrent use.
type Signer struct {
	secret string
}

// NewSigner returns a signer using secret (the key's webhook secret, used
// as-is). Signing is always performed because it is always accepted.
func NewSigner(secret string) *Signer {
	return &Signer{secret: secret}
}

// SignHeaders implements [noapay.Signer].
//
// signedBody is the body whose SHA-256 goes into the canonical string. For
// multipart uploads callers pass nil so the empty-string hash is used.
func (s *Signer) SignHeaders(method, pathWithQuery string, signedBody []byte) (map[string]string, error) {
	if s == nil || strings.TrimSpace(s.secret) == "" {
		return nil, &noapay.APIError{
			Code:    noapay.CodeSigningSecretMissing,
			Message: "API v2 requests are signed with the webhook secret, but it is empty; set NOAPAY_WEBHOOK_SECRET",
		}
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce, err := randomNonce()
	if err != nil {
		return nil, fmt.Errorf("noapay/v2: generate nonce: %w", err)
	}
	mac := hmac.New(sha256.New, []byte(s.secret))
	mac.Write([]byte(CanonicalString(timestamp, nonce, method, pathWithQuery, SHA256Hex(signedBody))))
	return map[string]string{
		HeaderTimestamp: timestamp,
		HeaderNonce:     nonce,
		HeaderSignature: "v1=" + hex.EncodeToString(mac.Sum(nil)),
	}, nil
}

func randomNonce() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// VerifyRequestSignature verifies an incoming signed API v2 request. It is
// useful for tests and for proxies that re-check signatures.
//
// signedBody is the body the signature covers: the raw request bytes, or nil
// for multipart uploads (which sign the empty string). now may be zero.
func VerifyRequestSignature(secret, method, pathWithQuery string, signedBody []byte, headers http.Header, now time.Time) error {
	if strings.TrimSpace(secret) == "" {
		return noapay.ErrMissingSecret
	}
	if headers == nil {
		return ErrInvalidSignature
	}
	timestamp := strings.TrimSpace(headers.Get(HeaderTimestamp))
	if !timestampPattern.MatchString(timestamp) {
		return ErrInvalidTimestamp
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrInvalidTimestamp
	}
	if now.IsZero() {
		now = time.Now()
	}
	if skew := now.Unix() - ts; skew > int64(SignatureWindow/time.Second) || skew < -int64(SignatureWindow/time.Second) {
		return ErrInvalidTimestamp
	}
	nonce := strings.TrimSpace(headers.Get(HeaderNonce))
	if !noncePattern.MatchString(nonce) {
		return ErrInvalidNonce
	}
	match := signaturePattern.FindStringSubmatch(strings.TrimSpace(headers.Get(HeaderSignature)))
	if match == nil {
		return ErrInvalidSignature
	}
	given, err := hex.DecodeString(match[1])
	if err != nil || len(given) != sha256.Size {
		return ErrInvalidSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(CanonicalString(timestamp, nonce, method, pathWithQuery, SHA256Hex(signedBody))))
	if subtle.ConstantTimeCompare(given, mac.Sum(nil)) != 1 {
		return ErrInvalidSignature
	}
	return nil
}
