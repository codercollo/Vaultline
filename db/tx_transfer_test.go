package db

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestTransferTx_ConcurrentAndBidirectional(t *testing.T) {
	ctx := context.Background()
	u1 := createRandomUser(t)
	u2 := createRandomUser(t)

	w1 := createRandomWallet(t, u1.Username, "USD", 10000)
	w2 := createRandomWallet(t, u2.Username, "USD", 10000)

	n := 6
	amount := int64(100)

	errs := make(chan error, n)
	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			fromID, toID := w1.ID, w2.ID
			if idx%2 == 1 {
				fromID, toID = w2.ID, w1.ID
			}
			_, err := testStore.TransferTx(ctx, TransferTxParams{
				TransactionID: uuid.New(),
				FromWalletID:  fromID,
				ToWalletID:    toID,
				Amount:        amount,
				Currency:      "USD",
			})
			errs <- err
		}(i)
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}

	updated1, err := testStore.GetWallet(ctx, w1.ID)
	require.NoError(t, err)
	updated2, err := testStore.GetWallet(ctx, w2.ID)
	require.NoError(t, err)

	require.Equal(t, int64(20000), updated1.Balance+updated2.Balance)
	require.Positive(t, updated1.Version)
	require.Positive(t, updated2.Version)
	require.NotEqual(t, updated1.Version, updated2.Version)
}

func TestTransferTx_DuplicateTransactionIDUnderConcurrency(t *testing.T) {
	ctx := context.Background()
	u1 := createRandomUser(t)
	u2 := createRandomUser(t)

	w1 := createRandomWallet(t, u1.Username, "USD", 1000)
	w2 := createRandomWallet(t, u2.Username, "USD", 200)

	txID := uuid.New()
	workers := 5
	var successes atomic.Int32
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := testStore.TransferTx(ctx, TransferTxParams{
				TransactionID: txID,
				FromWalletID:  w1.ID,
				ToWalletID:    w2.ID,
				Amount:        250,
				Currency:      "USD",
			})
			require.NoError(t, err)
			if !res.IdempotentHit {
				successes.Add(1)
			}
		}()
	}

	wg.Wait()
	require.Equal(t, int32(1), successes.Load())

	updated1, err := testStore.GetWallet(ctx, w1.ID)
	require.NoError(t, err)
	updated2, err := testStore.GetWallet(ctx, w2.ID)
	require.NoError(t, err)

	require.Equal(t, int64(750), updated1.Balance)
	require.Equal(t, int64(450), updated2.Balance)
}

func TestTransferTx_InsufficientFundsLeavesNoEvents(t *testing.T) {
	ctx := context.Background()
	u1 := createRandomUser(t)
	u2 := createRandomUser(t)

	w1 := createRandomWallet(t, u1.Username, "USD", 100)
	w2 := createRandomWallet(t, u2.Username, "USD", 500)

	txID := uuid.New()
	_, err := testStore.TransferTx(ctx, TransferTxParams{
		TransactionID: txID,
		FromWalletID:  w1.ID,
		ToWalletID:    w2.ID,
		Amount:        500,
		Currency:      "USD",
	})
	require.ErrorIs(t, err, ErrInsufficientFunds)

	events, evErr := testStore.ListEventsByTransaction(ctx, txID)
	require.NoError(t, evErr)
	require.Empty(t, events)

	cmd, cmdErr := testStore.GetCommand(ctx, txID)
	require.NoError(t, cmdErr)
	require.Equal(t, CommandStatusRejected, cmd.Status)
}
