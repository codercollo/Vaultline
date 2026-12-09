package gapi

import (
	"fmt"

	"github.com/codercollo/vaultline/db"
	"github.com/codercollo/vaultline/pb"
	"github.com/codercollo/vaultline/token"
	"github.com/codercollo/vaultline/util"
)

type Server struct {
	pb.UnimplementedVaultlineUserServiceServer
	pb.UnimplementedVaultlineWalletServiceServer
	config     util.Config
	store      db.Store
	tokenMaker token.Maker
}

func NewServer(config util.Config, store db.Store, tokenMaker token.Maker) (*Server, error) {
	if store == nil {
		return nil, fmt.Errorf("store must not be nil")
	}
	if tokenMaker == nil {
		return nil, fmt.Errorf("tokenMaker must not be nil")
	}
	return &Server{
		config:     config,
		store:      store,
		tokenMaker: tokenMaker,
	}, nil
}
