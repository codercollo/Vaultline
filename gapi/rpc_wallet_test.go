package gapi

import (
	"testing"

	"github.com/codercollo/vaultline/db"
	mockdb "github.com/codercollo/vaultline/db/mock"
	"github.com/codercollo/vaultline/pb"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCreditWalletBankerOnly(t *testing.T) {
	t.Run("DepositorForbidden", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		store := mockdb.NewMockStore(ctrl)
		srv := newTestServer(t, store)
		ctx := newAuthorizedContext(t, srv.tokenMaker, "alice", "depositor", srv.config.AccessTokenDuration)

		_, err := srv.Credit(ctx, &pb.CreditRequest{
			WalletId: 1,
			Amount:   "50.00",
			Currency: "USD",
		})
		require.Error(t, err)
		st, ok := status.FromError(err)
		require.True(t, ok)
		require.Equal(t, codes.PermissionDenied, st.Code())
	})

	t.Run("BankerAllowed", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		store := mockdb.NewMockStore(ctrl)
		store.EXPECT().
			CreditTx(gomock.Any(), gomock.Any()).
			Times(1).
			Return(db.CreditTxResult{
				Wallet: db.Wallet{
					ID:       1,
					Owner:    "alice",
					Currency: "USD",
					Balance:  5000,
					Version:  1,
					Status:   "active",
				},
			}, nil)

		srv := newTestServer(t, store)
		ctx := newAuthorizedContext(t, srv.tokenMaker, "ops_banker", "banker", srv.config.AccessTokenDuration)

		resp, err := srv.Credit(ctx, &pb.CreditRequest{
			WalletId: 1,
			Amount:   "50.00",
			Currency: "USD",
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
		require.Equal(t, "success", resp.GetStatus())
		require.Equal(t, int64(5000), resp.GetWallet().GetBalanceMinor())
	})
}
