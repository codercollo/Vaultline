package db

import (
	"context"
	"testing"

	"github.com/codercollo/vaultline/util"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func createRandomUser(t *testing.T) User {
	t.Helper()
	arg := CreateUserParams{
		Username:       util.RandomOwner(),
		HashedPassword: "secret-hash",
		FullName:       util.RandomOwner(),
		Email:          util.RandomEmail(),
		Role:           "depositor",
	}
	user, err := testStore.CreateUser(context.Background(), arg)
	require.NoError(t, err)
	require.Equal(t, arg.Username, user.Username)
	require.Equal(t, arg.Email, user.Email)
	return user
}

func createRandomWallet(t *testing.T, owner string, currency string, balance int64) Wallet {
	t.Helper()
	arg := CreateWalletParams{
		Owner:    owner,
		Currency: currency,
		Balance:  balance,
		Version:  0,
		Status:   "active",
	}
	wallet, err := testStore.CreateWallet(context.Background(), arg)
	require.NoError(t, err)
	require.Equal(t, owner, wallet.Owner)
	require.Equal(t, currency, wallet.Currency)
	require.Equal(t, balance, wallet.Balance)
	return wallet
}

func TestCreateAndGetWallet(t *testing.T) {
	user := createRandomUser(t)
	w1 := createRandomWallet(t, user.Username, "USD", 1000)

	w2, err := testStore.GetWallet(context.Background(), w1.ID)
	require.NoError(t, err)
	require.Equal(t, w1.ID, w2.ID)
	require.Equal(t, w1.Owner, w2.Owner)
	require.Equal(t, w1.Currency, w2.Currency)
	require.Equal(t, w1.Balance, w2.Balance)
	require.Equal(t, w1.Status, w2.Status)
}

func TestEventsAreImmutable(t *testing.T) {
	ctx := context.Background()
	user := createRandomUser(t)
	wallet := createRandomWallet(t, user.Username, "USD", 0)

	txID := uuid.New()
	res, err := testStore.CreditTx(ctx, CreditTxParams{
		TransactionID: txID,
		WalletID:      wallet.ID,
		Amount:        500,
		Currency:      "USD",
	})
	require.NoError(t, err)

	sqlStore, ok := testStore.(*SQLStore)
	require.True(t, ok)

	_, err = sqlStore.connPool.Exec(ctx, "UPDATE events SET amount = 999 WHERE seq = $1", res.CreditEvent.Seq)
	require.Error(t, err)
	require.Contains(t, err.Error(), "events are immutable")

	_, err = sqlStore.connPool.Exec(ctx, "DELETE FROM events WHERE seq = $1", res.CreditEvent.Seq)
	require.Error(t, err)
	require.Contains(t, err.Error(), "events are immutable")
}
