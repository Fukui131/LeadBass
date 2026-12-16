package router

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/auth"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const testUserID = "eda01218-a56c-4a2f-8228-a15fd03a1b97"

type jwksHandler http.HandlerFunc

func (handler jwksHandler) RoundTrip(r *http.Request) (*http.Response, error) {
	response := httptest.NewRecorder()
	handler(response, r)
	return response.Result(), nil
}

func newSigningKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func jwk(kid string, key *ecdsa.PrivateKey) map[string]string {
	return map[string]string{
		"kid": kid, "kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig",
		"x": base64.RawURLEncoding.EncodeToString(key.X.FillBytes(make([]byte, 32))),
		"y": base64.RawURLEncoding.EncodeToString(key.Y.FillBytes(make([]byte, 32))),
	}
}

func signJWT(t *testing.T, key any, method jwt.SigningMethod, kid string, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(method, claims)
	if kid != "" {
		token.Header["kid"] = kid
	}
	raw, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + raw
}

func meRequest(engine http.Handler, headers ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/users/me?user_id=ignored", nil)
	for _, header := range headers {
		request.Header.Add("Authorization", header)
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	return response
}

func TestMeJWT(t *testing.T) {
	first, rotated, untrusted := newSigningKey(t), newSigningKey(t), newSigningKey(t)
	var requests atomic.Int32
	var useRotated atomic.Bool
	jwks := jwksHandler(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		requests.Add(1)
		key := jwk("first", first)
		if useRotated.Load() {
			key = jwk("rotated", rotated)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{key}})
	})

	issuer := "https://project.supabase.example/auth/v1"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	verifier, err := auth.New(ctx, issuer, jwks)
	if err != nil {
		t.Fatal(err)
	}
	engine := New([]string{"https://leadbass.example"}, nil, verifier, nil, nil, nil)

	claims := func() jwt.MapClaims {
		return jwt.MapClaims{
			"iss": issuer, "aud": []string{"authenticated"}, "sub": testUserID,
			"role": "authenticated", "exp": time.Now().Add(time.Minute).Unix(),
			"email": "test@example.com", "is_anonymous": false,
			"user_metadata": map[string]string{"user_id": "ignored"},
		}
	}

	other := "a44a945e-2183-46c1-a777-aad0c88b0c04"
	valid := claims()
	valid["user_metadata"] = map[string]string{"user_id": other}
	good := signJWT(t, first, jwt.SigningMethodES256, "first", valid)
	t.Run("only verified subject identifies actor", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/users/me?user_id="+other,
			strings.NewReader(`{"user_id":"`+other+`"}`))
		c.Request.Header.Set("Authorization", good)
		c.Request.Header.Set("X-User-ID", other)
		c.Params = gin.Params{{Key: "user_id", Value: other}}
		verifier.Required(c)
		id, err := auth.CurrentUserID(c)
		if c.IsAborted() || err != nil || id.String() != testUserID {
			t.Fatal("verified subject was not preserved")
		}
	})
	for _, tt := range []struct {
		name string
		auth []string
		code int
	}{
		{"valid", []string{good}, http.StatusOK},
		{"valid again", []string{good}, http.StatusOK},
		{"missing", nil, http.StatusUnauthorized},
		{"wrong scheme", []string{"Basic " + good}, http.StatusUnauthorized},
		{"duplicate", []string{good, good}, http.StatusUnauthorized},
		{"malformed", []string{"Bearer bad.jwt"}, http.StatusUnauthorized},
		{"wrong signature", []string{signJWT(t, untrusted, jwt.SigningMethodES256, "first", claims())}, http.StatusUnauthorized},
		{"wrong algorithm", []string{signJWT(t, []byte("test-key"), jwt.SigningMethodHS256, "first", claims())}, http.StatusUnauthorized},
		{"missing kid", []string{signJWT(t, first, jwt.SigningMethodES256, "", claims())}, http.StatusUnauthorized},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := meRequest(engine, tt.auth...)
			if response.Code != tt.code {
				t.Fatalf("got HTTP %d, want %d", response.Code, tt.code)
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Error("response must not be cached")
			}
			if tt.code == http.StatusOK && response.Body.String() != `{"id":"`+testUserID+`","email":"test@example.com"}` {
				t.Errorf("unexpected user response %s", response.Body.String())
			}
		})
	}

	for _, tt := range []struct {
		name  string
		claim string
		value any
		code  int
	}{
		{"expired", "exp", time.Now().Add(-time.Minute).Unix(), http.StatusUnauthorized},
		{"missing expiry", "exp", nil, http.StatusUnauthorized},
		{"future start", "nbf", time.Now().Add(time.Minute).Unix(), http.StatusUnauthorized},
		{"wrong issuer", "iss", issuer + "/other", http.StatusUnauthorized},
		{"wrong audience", "aud", "anon", http.StatusUnauthorized},
		{"missing subject", "sub", nil, http.StatusUnauthorized},
		{"invalid subject", "sub", "user-id", http.StatusUnauthorized},
		{"zero subject", "sub", "00000000-0000-0000-0000-000000000000", http.StatusUnauthorized},
		{"wrong role", "role", "other", http.StatusForbidden},
		{"anonymous", "is_anonymous", true, http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bad := claims()
			if tt.value == nil {
				delete(bad, tt.claim)
			} else {
				bad[tt.claim] = tt.value
			}
			response := meRequest(engine, signJWT(t, first, jwt.SigningMethodES256, "first", bad))
			if response.Code != tt.code {
				t.Fatalf("got HTTP %d, want %d", response.Code, tt.code)
			}
		})
	}

	if got := requests.Load(); got != 1 {
		t.Fatalf("expected keys to be cached, got %d requests", got)
	}
	useRotated.Store(true)
	newToken := signJWT(t, rotated, jwt.SigningMethodES256, "rotated", claims())
	if response := meRequest(engine, newToken); response.Code != http.StatusOK {
		t.Fatalf("rotated key returned HTTP %d", response.Code)
	}
	if response := meRequest(engine, good); response.Code != http.StatusUnauthorized {
		t.Fatalf("removed key returned HTTP %d", response.Code)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("expected one refresh after rotation, got %d total requests", got)
	}
}

func TestMeWithoutJWTKeys(t *testing.T) {
	jwks := jwksHandler(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	issuer := "https://project.supabase.example/auth/v1"
	unavailable, err := auth.New(ctx, issuer, jwks)
	if err != nil {
		t.Fatal(err)
	}

	header := signJWT(t, newSigningKey(t), jwt.SigningMethodES256, "missing", jwt.MapClaims{
		"iss": issuer, "aud": "authenticated", "sub": testUserID,
		"role": "authenticated", "exp": time.Now().Add(time.Minute).Unix(),
	})

	for _, verifier := range []*auth.Verifier{nil, unavailable} {
		engine := New([]string{"https://leadbass.example"}, nil, verifier, nil, nil, nil)
		response := meRequest(engine, header)
		if response.Code != http.StatusUnauthorized || response.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("me returned HTTP %d with headers %v", response.Code, response.Header())
		}
	}
}

func TestMeCORS(t *testing.T) {
	engine := New([]string{"https://leadbass.example"}, nil, nil, nil, nil, nil)
	for _, origin := range []string{"https://leadbass.example", "https://other.example"} {
		request := httptest.NewRequest(http.MethodOptions, "/api/v1/users/me", nil)
		request.Header.Set("Origin", origin)
		request.Header.Set("Access-Control-Request-Method", "GET")
		request.Header.Set("Access-Control-Request-Headers", "Authorization")
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)

		if origin == "https://leadbass.example" {
			headers := strings.Split(strings.ToLower(response.Header().Get("Access-Control-Allow-Headers")), ",")
			if response.Code != http.StatusNoContent || response.Header().Get("Access-Control-Allow-Origin") != origin ||
				!slices.ContainsFunc(headers, func(header string) bool { return strings.TrimSpace(header) == "authorization" }) {
				t.Fatalf("unexpected preflight response HTTP %d, headers %v", response.Code, response.Header())
			}
		} else if response.Code != http.StatusForbidden || response.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("unexpected response for other origin HTTP %d, headers %v", response.Code, response.Header())
		}
	}
}
