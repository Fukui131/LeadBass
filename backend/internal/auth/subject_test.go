package auth

import (
	"errors"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestCurrentUserID(t *testing.T) {
	id := uuid.New()
	if _, err := CurrentUserID(nil); !errors.Is(err, ErrInvalidSubject) {
		t.Fatal("nil context accepted")
	}
	for _, tc := range []struct {
		name  string
		value any
		want  uuid.UUID
	}{
		{"missing", nil, uuid.Nil},
		{"wrong type", id, uuid.Nil},
		{"malformed", User{ID: "invalid"}, uuid.Nil},
		{"noncanonical", User{ID: strings.ReplaceAll(id.String(), "-", "")}, uuid.Nil},
		{"zero", User{ID: uuid.Nil.String()}, uuid.Nil},
		{"verified", User{ID: id.String()}, id},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &gin.Context{}
			c.Set("leadbass.auth.user", User{ID: uuid.NewString()})
			if tc.value != nil {
				c.Set(userKey{}, tc.value)
			}
			got, err := CurrentUserID(c)
			if got != tc.want || (tc.want == uuid.Nil && !errors.Is(err, ErrInvalidSubject)) || (tc.want != uuid.Nil && err != nil) {
				t.Fatal("unexpected subject or error")
			}
		})
	}
}
