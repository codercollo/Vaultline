package gapi

import (
	"context"
	"testing"

	"github.com/codercollo/vaultline/db"
	mockdb "github.com/codercollo/vaultline/db/mock"
	"github.com/codercollo/vaultline/pb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestBalanceTransferAPI(t *testing.T) {
	txID := uuid.New()

	testCases := []struct {
		name       string
		req        *pb.BalanceTransferRequest
		buildCtx   func(t *testing.T, srv *Server) context.Context
		buildStubs func(store *mockdb.MockStore)
		checkResp  func(t *testing.T, resp *pb.BalanceTransferResponse, err error)
	}{
		{
			name: "OK",
			req: &pb.BalanceTransferRequest{
				FromAccount:   "1",
				ToAccount:     "2",
				Amount:        "12.50",
				Currency:      "USD",
				TransactionId: txID.String(),
			},
			buildCtx: func(t *testing.T, srv *Server) context.Context {
				return newAuthorizedContext(t, srv.tokenMaker, "alice", "depositor", srv.config.AccessTokenDuration)
			},
			buildStubs: func(store *mockdb.MockStore) {
				store.EXPECT().
					GetWallet(gomock.Any(), int64(1)).
					Times(1).
					Return(db.Wallet{ID: 1, Owner: "alice", Currency: "USD", Status: "active"}, nil)

				store.EXPECT().
					TransferTx(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.TransferTxResult{
						Command: db.Command{
							TransactionID: txID,
							Status:        db.CommandStatusApplied,
						},
					}, nil)
			},
			checkResp: func(t *testing.T, resp *pb.BalanceTransferResponse, err error) {
				require.NoError(t, err)
				require.NotNil(t, resp)
				require.Equal(t, "success", resp.GetStatus())
				require.Equal(t, txID.String(), resp.GetTransactionId())
			},
		},
		{
			name: "Unauthenticated",
			req: &pb.BalanceTransferRequest{
				FromAccount:   "1",
				ToAccount:     "2",
				Amount:        "12.50",
				Currency:      "USD",
				TransactionId: txID.String(),
			},
			buildCtx: func(t *testing.T, srv *Server) context.Context {
				return context.Background()
			},
			buildStubs: func(store *mockdb.MockStore) {},
			checkResp: func(t *testing.T, resp *pb.BalanceTransferResponse, err error) {
				require.Error(t, err)
				st, ok := status.FromError(err)
				require.True(t, ok)
				require.Equal(t, codes.Unauthenticated, st.Code())
			},
		},
		{
			name: "InsufficientFunds",
			req: &pb.BalanceTransferRequest{
				FromAccount:   "1",
				ToAccount:     "2",
				Amount:        "999.00",
				Currency:      "USD",
				TransactionId: txID.String(),
			},
			buildCtx: func(t *testing.T, srv *Server) context.Context {
				return newAuthorizedContext(t, srv.tokenMaker, "alice", "depositor", srv.config.AccessTokenDuration)
			},
			buildStubs: func(store *mockdb.MockStore) {
				store.EXPECT().
					GetWallet(gomock.Any(), int64(1)).
					Times(1).
					Return(db.Wallet{ID: 1, Owner: "alice", Currency: "USD", Status: "active"}, nil)

				store.EXPECT().
					TransferTx(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.TransferTxResult{}, db.ErrInsufficientFunds)
			},
			checkResp: func(t *testing.T, resp *pb.BalanceTransferResponse, err error) {
				require.Error(t, err)
				st, ok := status.FromError(err)
				require.True(t, ok)
				require.Equal(t, codes.FailedPrecondition, st.Code())
			},
		},
	}

	for i := range testCases {
		tc := testCases[i]
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			store := mockdb.NewMockStore(ctrl)
			tc.buildStubs(store)

			srv := newTestServer(t, store)
			ctx := tc.buildCtx(t, srv)

			resp, err := srv.BalanceTransfer(ctx, tc.req)
			tc.checkResp(t, resp, err)
		})
	}
}
