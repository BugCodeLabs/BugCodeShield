package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testUser = "0b9f7f0e-7a55-4b0b-9a53-3a3f5b0a1c11"

func testService() *Service {
	return New(nil, "0123456789abcdef0123456789abcdef", time.Hour)
}

func TestTokenRoundTrip(t *testing.T) {
	s := testService()
	token, err := s.sign(testUser)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.ParseToken(token); err != nil || got != testUser {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestParseTokenRejectsForgeries(t *testing.T) {
	s := testService()
	sign := func(method jwt.SigningMethod, key any, claims jwt.MapClaims) string {
		token, err := jwt.NewWithClaims(method, claims).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	future := time.Now().Add(time.Hour).Unix()
	cases := map[string]string{
		"alg none":    sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, jwt.MapClaims{"sub": testUser, "exp": future}),
		"other key":   sign(jwt.SigningMethodHS256, []byte("another secret"), jwt.MapClaims{"sub": testUser, "exp": future}),
		"expired":     sign(jwt.SigningMethodHS256, s.secret, jwt.MapClaims{"sub": testUser, "exp": time.Now().Add(-time.Hour).Unix()}),
		"no expiry":   sign(jwt.SigningMethodHS256, s.secret, jwt.MapClaims{"sub": testUser}),
		"bad subject": sign(jwt.SigningMethodHS256, s.secret, jwt.MapClaims{"sub": "admin", "exp": future}),
	}
	for name, token := range cases {
		if _, err := s.ParseToken(token); err == nil {
			t.Errorf("%s: token was accepted", name)
		}
	}
}

func TestAttemptLimiter(t *testing.T) {
	now := time.Now()
	l := newAttemptLimiter(3, time.Minute)
	l.now = func() time.Time { return now }
	for i := 0; i < 3; i++ {
		if !l.take("a") {
			t.Fatalf("attempt %d was refused", i+1)
		}
	}
	if l.take("a") {
		t.Fatal("fourth attempt was allowed")
	}
	if !l.take("b") {
		t.Fatal("another key was refused")
	}
	now = now.Add(time.Minute)
	if !l.take("a") {
		t.Fatal("attempt after the window was refused")
	}
	l.clear("a")
	if _, ok := l.entries["a"]; ok {
		t.Fatal("clear kept the entry")
	}
}

func TestRegisterValidatesInput(t *testing.T) {
	cases := map[string]string{
		"display-name email": `{"email":"Bob <bob@example.com>","name":"Bob","password":"longenough"}`,
		"no domain":          `{"email":"bob@","name":"Bob","password":"longenough"}`,
		"short password":     `{"email":"bob@example.com","name":"Bob","password":"short"}`,
		"bcrypt limit":       `{"email":"bob@example.com","name":"Bob","password":"` + strings.Repeat("x", 73) + `"}`,
		"oversized body":     `{"email":"` + strings.Repeat("x", 2<<20) + `"}`,
	}
	for name, body := range cases {
		w := httptest.NewRecorder()
		testService().Register(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d", name, w.Code)
		}
	}
}
