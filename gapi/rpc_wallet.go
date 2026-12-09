package gapi

import (
	"context"
	"strings"

	"github.com/codercollo/vaultline/db"
	"github.com/codercollo/vaultline/pb"
	"github.com/codercollo/vaultline/util"
	"github.com/codercollo/vaultline/val"
	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func convertWallet(w db.Wallet) *pb.Wallet {
	decStr, err := util.MinorUnitsToDecimal(w.Balance, w.Currency)
	if err != nil {
		decStr = ""
	}
	return &pb.Wallet{
		Id:             w.ID,
		Owner:          w.Owner,
		Currency:       w.Currency,
		BalanceMinor:   w.Balance,
		BalanceDecimal: decStr,
		Version:        w.Version,
		Status:         w.Status,
		CreatedAt:      timestamppb.New(w.CreatedAt),
	}
}

func (server *Server) CreateWallet(ctx context.Context, req *pb.CreateWalletRequest) (*pb.CreateWalletResponse, error) {
	authPayload, err := server.authorizeUser(ctx, "depositor", "banker")
	if err != nil {
		return nil, err
	}

	var violations []*errdetails.BadRequest_FieldViolation
	if err := val.ValidateUsername(req.GetOwner()); err != nil {
		violations = append(violations, fieldViolation("owner", err))
	}
	if err := val.ValidateCurrency(req.GetCurrency()); err != nil {
		violations = append(violations, fieldViolation("currency", err))
	}
	if len(violations) > 0 {
		return nil, invalidArgumentError(violations)
	}

	if authPayload.Role != "banker" && authPayload.Username != req.GetOwner() {
		return nil, status.Errorf(codes.PermissionDenied, "cannot create wallet for another user")
	}

	currency := strings.ToUpper(strings.TrimSpace(req.GetCurrency()))
	wallet, err := server.store.CreateWallet(ctx, db.CreateWalletParams{
		Owner:    req.GetOwner(),
		Currency: currency,
		Balance:  0,
		Version:  0,
		Status:   "active",
	})
	if err != nil {
		return nil, mapLedgerOrDBError(err)
	}

	return &pb.CreateWalletResponse{
		Wallet: convertWallet(wallet),
	}, nil
}

func (server *Server) GetWallet(ctx context.Context, req *pb.GetWalletRequest) (*pb.GetWalletResponse, error) {
	authPayload, err := server.authorizeUser(ctx, "depositor", "banker")
	if err != nil {
		return nil, err
	}

	if req.GetId() <= 0 {
		return nil, invalidArgumentError([]*errdetails.BadRequest_FieldViolation{
			fieldViolation("id", val.ValidateString("", 1, 1)),
		})
	}

	wallet, err := server.store.GetWallet(ctx, req.GetId())
	if err != nil {
		return nil, mapLedgerOrDBError(err)
	}

	if authPayload.Role != "banker" && wallet.Owner != authPayload.Username {
		return nil, status.Errorf(codes.PermissionDenied, "cannot access wallet owned by %s", wallet.Owner)
	}

	return &pb.GetWalletResponse{
		Wallet: convertWallet(wallet),
	}, nil
}

func (server *Server) Credit(ctx context.Context, req *pb.CreditRequest) (*pb.CreditResponse, error) {
	// Banker-only endpoint per spec §1.3 & §11
	_, err := server.authorizeUser(ctx, "banker")
	if err != nil {
		return nil, err
	}

	var violations []*errdetails.BadRequest_FieldViolation
	if req.GetWalletId() <= 0 {
		violations = append(violations, fieldViolation("wallet_id", val.ValidateString("", 1, 1)))
	}
	if err := val.ValidateCurrency(req.GetCurrency()); err != nil {
		violations = append(violations, fieldViolation("currency", err))
	}
	currency := strings.ToUpper(strings.TrimSpace(req.GetCurrency()))
	amountMinor, amountErr := val.ValidateAmountString(req.GetAmount(), currency)
	if amountErr != nil {
		violations = append(violations, fieldViolation("amount", amountErr))
	}

	txID := uuid.New()
	if strings.TrimSpace(req.GetTransactionId()) != "" {
		parsedID, idErr := val.ValidateUUID(req.GetTransactionId())
		if idErr != nil {
			violations = append(violations, fieldViolation("transaction_id", idErr))
		} else {
			txID = parsedID
		}
	}

	if len(violations) > 0 {
		return nil, invalidArgumentError(violations)
	}

	res, err := server.store.CreditTx(ctx, db.CreditTxParams{
		TransactionID: txID,
		WalletID:      req.GetWalletId(),
		Amount:        amountMinor,
		Currency:      currency,
	})
	if err != nil {
		return nil, mapLedgerOrDBError(err)
	}

	return &pb.CreditResponse{
		Status:        "success",
		TransactionId: txID.String(),
		Wallet:        convertWallet(res.Wallet),
	}, nil
}
