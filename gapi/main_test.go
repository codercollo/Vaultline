package gapi

import (
	"context"
	"fmt"
	"testing"
	"time"

	mockdb "github.com/codercollo/vaultline/db/mock"
	"github.com/codercollo/vaultline/token"
	"github.com/codercollo/vaultline/util"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"
)

func newTestServer(t *testing.T, store *mockdb.MockStore) *Server {
	t.Helper()
	config := util.Config{
		AccessTokenDuration:  15 * time.Minute,
		RefreshTokenDuration: 24 * time.Hour,
	}
	maker, err := token.NewPasetoMaker(util.RandomString(32))
	require.NoError(t, err)

	srv, err := NewServer(config, store, maker)
	require.NoError(t, err)
	return srv
}

func newAuthorizedContext(t *testing.T, maker token.Maker, username string, role string, duration time.Duration) context.Context {
	t.Helper()
	tkn, _, err := maker.CreateToken(username, role, duration)
	require.NoError(t, err)

	md := metadata.Pairs(authorizationHeaderKey, fmt.Sprintf("%s %s", authorizationBearerType, tkn))
	return metadata.NewIncomingContext(context.Background(), md)
}
