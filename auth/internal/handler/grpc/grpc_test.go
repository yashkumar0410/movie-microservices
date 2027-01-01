package grpc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"movieexample.com/gen"
)

func TestTokens(t *testing.T) {
	ctx := context.Background()
	h := New(func() []byte { return []byte("secret") })

	_, err := h.GetToken(ctx, &gen.GetTokenRequest{Username: "alex"})
	assert.Equal(t, codes.Unauthenticated, status.Code(err), "missing password")

	token, err := h.GetToken(ctx, &gen.GetTokenRequest{Username: "alex", Password: "password"})
	assert.NoError(t, err)
	res, err := h.ValidateToken(ctx, &gen.ValidateTokenRequest{Token: token.Token})
	assert.NoError(t, err)
	assert.Equal(t, "alex", res.Username)

	other := New(func() []byte { return []byte("another secret") })
	_, err = other.ValidateToken(ctx, &gen.ValidateTokenRequest{Token: token.Token})
	assert.Equal(t, codes.Unauthenticated, status.Code(err), "token signed with another secret")
}
