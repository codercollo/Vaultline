package gapi

import (
	"context"
	"testing"

	mockdb "github.com/codercollo/vaultline/db/mock"
	"github.com/codercollo/vaultline/pb"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCreateUserValidation(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	store := mockdb.NewMockStore(ctrl)
	srv := newTestServer(t, store)

	_, err := srv.CreateUser(context.Background(), &pb.CreateUserRequest{
		Username: "bad username!",
		Password: "123",
		FullName: "",
		Email:    "not-an-email",
	})
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	require.Equal(t, codes.InvalidArgument, st.Code())
}
