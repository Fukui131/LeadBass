package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

type userKey struct{}

var ErrInvalidSubject = errors.New("missing or invalid authenticated subject")

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type claims struct {
	jwt.RegisteredClaims
	Email       string `json:"email"`
	Role        string `json:"role"`
	IsAnonymous bool   `json:"is_anonymous"`
}

type Verifier struct {
	keys   keyfunc.Keyfunc
	parser *jwt.Parser
}

func New(ctx context.Context, issuer string, transport http.RoundTripper) (*Verifier, error) {
	if issuer == "" {
		return nil, nil
	}

	keys, err := keyfunc.NewDefaultOverrideCtx(ctx, []string{issuer + "/.well-known/jwks.json"}, keyfunc.Override{
		Client: &http.Client{
			Timeout:   3 * time.Second,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		HTTPTimeout:       3 * time.Second,
		RefreshInterval:   5 * time.Minute,
		RefreshUnknownKID: rate.NewLimiter(rate.Every(15*time.Second), 1),
		RateLimitWaitMax:  3 * time.Second,
		RefreshErrorHandlerFunc: func(string) func(context.Context, error) {
			return func(ctx context.Context, _ error) {
				slog.WarnContext(ctx, "Supabase JWKS refresh failed")
			}
		},
	})
	if err != nil {
		return nil, errors.New("could not initialize Supabase JWT verifier")
	}

	return &Verifier{
		keys: keys,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{jwt.SigningMethodES256.Alg(), jwt.SigningMethodRS256.Alg()}),
			jwt.WithIssuer(issuer),
			jwt.WithAudience("authenticated"),
			jwt.WithExpirationRequired(),
			jwt.WithIssuedAt(),
		),
	}, nil
}

func (v *Verifier) Required(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	raw := bearerToken(c.Request.Header)
	if v == nil || raw == "" {
		unauthorized(c)
		return
	}

	var parsed claims
	key := v.keys.KeyfuncCtx(c.Request.Context())
	token, err := v.parser.ParseWithClaims(raw, &parsed, func(token *jwt.Token) (any, error) {
		kid, ok := token.Header["kid"].(string)
		if !ok || kid == "" {
			return nil, errors.New("missing JWT key ID")
		}
		return key(token)
	})

	id, subjectError := parseSubject(parsed.Subject)
	if err != nil || !token.Valid || subjectError != nil {
		unauthorized(c)
		return
	}
	if parsed.Role != "authenticated" || parsed.IsAnonymous {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	c.Set(userKey{}, User{ID: id.String(), Email: parsed.Email})
	c.Next()
}

func CurrentUser(c *gin.Context) User {
	value, _ := c.Get(userKey{})
	user, _ := value.(User)
	return user
}

// CurrentUserID is the only source of the actor for business handlers after Required.
func CurrentUserID(c *gin.Context) (uuid.UUID, error) {
	if c == nil {
		return uuid.Nil, ErrInvalidSubject
	}
	return parseSubject(CurrentUser(c).ID)
}

func parseSubject(subject string) (uuid.UUID, error) {
	id, err := uuid.Parse(subject)
	if err != nil || id == uuid.Nil || !strings.EqualFold(id.String(), subject) {
		return uuid.Nil, ErrInvalidSubject
	}
	return id, nil
}

func bearerToken(header http.Header) string {
	values := header.Values("Authorization")
	if len(values) != 1 {
		return ""
	}
	scheme, token, _ := strings.Cut(values[0], " ")
	token = strings.TrimLeft(token, " ")
	if !strings.EqualFold(scheme, "Bearer") || len(token) > 16*1024 ||
		strings.ContainsAny(token, " \t\r\n,") {
		return ""
	}
	return token
}

func unauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
}
