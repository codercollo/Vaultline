package token

import (
	"testing"
	"time"

	"github.com/codercollo/vaultline/util"
	"github.com/stretchr/testify/require"
)

func TestPasetoMaker(t *testing.T) {
	maker, err := NewPasetoMaker(util.RandomString(32))
	require.NoError(t, err)

	username := util.RandomOwner()
	role := "depositor"
	duration := time.Minute

	tkn, payload, err := maker.CreateToken(username, role, duration)
	require.NoError(t, err)
	require.NotEmpty(t, tkn)
	require.NotNil(t, payload)

	verified, err := maker.VerifyToken(tkn)
	require.NoError(t, err)
	require.Equal(t, payload.ID, verified.ID)
	require.Equal(t, username, verified.Username)
	require.Equal(t, role, verified.Role)
}

func TestExpiredPasetoMaker(t *testing.T) {
	maker, err := NewPasetoMaker(util.RandomString(32))
	require.NoError(t, err)

	tkn, _, err := maker.CreateToken(util.RandomOwner(), "depositor", -time.Minute)
	require.NoError(t, err)

	_, err = maker.VerifyToken(tkn)
	require.ErrorIs(t, err, ErrExpiredToken)
}

func TestJWTMaker(t *testing.T) {
	maker, err := NewJWTMaker(util.RandomString(32))
	require.NoError(t, err)

	username := util.RandomOwner()
	role := "banker"
	duration := time.Minute

	tkn, payload, err := maker.CreateToken(username, role, duration)
	require.NoError(t, err)
	require.NotEmpty(t, tkn)

	verified, err := maker.VerifyToken(tkn)
	require.NoError(t, err)
	require.Equal(t, payload.ID, verified.ID)
	require.Equal(t, username, verified.Username)
	require.Equal(t, role, verified.Role)
}
