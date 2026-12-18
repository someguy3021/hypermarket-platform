package authjwt

// Unit tests for the HS256 access-token validator: the happy path (claims
// → identity) and every rejection branch (wrong key, wrong method, wrong
// issuer, garbage tokens).

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func sign(t *testing.T, secret string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	s, err := tok.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

func TestParseHappyPath(t *testing.T) {
	v := New("shared-secret")
	token := sign(t, "shared-secret", jwt.MapClaims{
		"iss":  "hm-auth",
		"sub":  "u-1",
		"role": "seller",
		"exp":  time.Now().Add(time.Hour).Unix(),
	})
	id, err := v.Parse(token)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if id.UserID != "u-1" || id.Role != "seller" {
		t.Fatalf("identity drifted: %+v", id)
	}
}

func TestParseRejections(t *testing.T) {
	v := New("shared-secret")
	valid := func() jwt.MapClaims {
		return jwt.MapClaims{
			"iss": "hm-auth", "sub": "u-1", "role": "buyer",
			"exp": time.Now().Add(time.Hour).Unix(),
		}
	}

	// Signed with a different secret (key confusion).
	if _, err := v.Parse(sign(t, "other-secret", valid())); err == nil {
		t.Fatal("foreign key must be rejected")
	}
	// Expired.
	expired := valid()
	expired["exp"] = time.Now().Add(-time.Hour).Unix()
	if _, err := v.Parse(sign(t, "shared-secret", expired)); err == nil {
		t.Fatal("expired token must be rejected")
	}
	// Wrong issuer.
	wrongIss := valid()
	wrongIss["iss"] = "other-issuer"
	if _, err := v.Parse(sign(t, "shared-secret", wrongIss)); err == nil {
		t.Fatal("wrong issuer must be rejected")
	}
	// Non-HMAC signing method (alg confusion).
	tok := jwt.NewWithClaims(jwt.SigningMethodNone, valid())
	none, err := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign none: %v", err)
	}
	if _, err := v.Parse(none); err == nil {
		t.Fatal("none algorithm must be rejected")
	}
	// Garbage.
	if _, err := v.Parse("not-a-token"); err == nil {
		t.Fatal("garbage must be rejected")
	}
}
