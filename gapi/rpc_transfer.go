package gapi

import (
	"context"
	"strings"

	"github.com/codercollo/vaultline/db"
	"github.com/codercollo/vaultline/pb"
	"github.com/codercollo/vaultline/val"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (server *Server) BalanceTransfer(ctx context.Context, req *pb.BalanceTransferRequest) (*pb.BalanceTransferResponse, error) {
	authPayload, err := server.authorizeUser(ctx, "depositor", "banker")
	if err != nil {
		return nil, err
	}

	violations := validateBalanceTransferRequest(req)
	if len(violations) > 0 {
		return nil, invalidArgumentError(violations)
	}

	fromID, err := val.ValidateAccountID(req.GetFromAccount())
	if err != nil {
		return nil, invalidArgumentError([]*errdetails.BadRequest_FieldViolation{
			fieldViolation("from_account", err),
		})
	}

	toID, err := val.ValidateAccountID(req.GetToAccount())
	if err != nil {
		return nil, invalidArgumentError([]*errdetails.BadRequest_FieldViolation{
			fieldViolation("to_account", err),
		})
	}

	txID, err := val.ValidateUUID(req.GetTransactionId())
	if err != nil {
		return nil, invalidArgumentError([]*errdetails.BadRequest_FieldViolation{
			fieldViolation("transaction_id", err),
		})
	}

	currency := strings.ToUpper(strings.TrimSpace(req.GetCurrency()))
	amountMinor, err := val.ValidateAmountString(req.GetAmount(), currency)
	if err != nil {
		return nil, invalidArgumentError([]*errdetails.BadRequest_FieldViolation{
			fieldViolation("amount", err),
		})
	}

	// Enforce ownership unless caller is a banker
	if authPayload.Role != "banker" {
		fromWallet, wErr := server.store.GetWallet(ctx, fromID)
		if wErr != nil {
			return nil, mapLedgerOrDBError(wErr)
		}
		if fromWallet.Owner != authPayload.Username {
			return nil, status.Errorf(codes.PermissionDenied, "cannot transfer from wallet owned by %s", fromWallet.Owner)
		}
	}

	res, err := server.store.TransferTx(ctx, db.TransferTxParams{
		TransactionID: txID,
		Actor:         authPayload.Username,
		FromWalletID:  fromID,
		ToWalletID:    toID,
		Amount:        amountMinor,
		Currency:      currency,
	})
	if err != nil {
		return nil, mapLedgerOrDBError(err)
	}

	respStatus := "success"
	switch res.Command.Status {
	case db.CommandStatusReceived:
		respStatus = "pending"
	case db.CommandStatusRejected:
		respStatus = "failed"
	case db.CommandStatusApplied:
		respStatus = "success"
	}

	return &pb.BalanceTransferResponse{
		Status:        respStatus,
		TransactionId: txID.String(),
	}, nil
}

func (server *Server) GetTransfer(ctx context.Context, req *pb.GetTransferRequest) (*pb.GetTransferResponse, error) {
	authPayload, err := server.authorizeUser(ctx, "depositor", "banker")
	if err != nil {
		return nil, err
	}

	txID, err := val.ValidateUUID(req.GetTransactionId())
	if err != nil {
		return nil, invalidArgumentError([]*errdetails.BadRequest_FieldViolation{
			fieldViolation("transaction_id", err),
		})
	}

	cmd, err := server.store.GetCommand(ctx, txID)
	if err != nil {
		return nil, mapLedgerOrDBError(err)
	}

	// If depositor, verify involvement via associated wallet ownership
	if authPayload.Role != "banker" {
		evs, evErr := server.store.ListEventsByTransaction(ctx, txID)
		if evErr != nil {
			return nil, mapLedgerOrDBError(evErr)
		}
		ownsAny := false
		for _, ev := range evs {
			w, wErr := server.store.GetWallet(ctx, ev.WalletID)
			if wErr == nil && w.Owner == authPayload.Username {
				ownsAny = true
				break
			}
		}
		if !ownsAny && len(evs) > 0 {
			return nil, status.Errorf(codes.PermissionDenied, "access denied to transfer %s", txID)
		}
	}

	rejectReason := ""
	if cmd.RejectReason != nil {
		rejectReason = *cmd.RejectReason
	}

	return &pb.GetTransferResponse{
		TransactionId: cmd.TransactionID.String(),
		Type:          cmd.Type,
		Status:        cmd.Status,
		RejectReason:  rejectReason,
		CreatedAt:     timestamppb.New(cmd.CreatedAt),
	}, nil
}

func validateBalanceTransferRequest(req *pb.BalanceTransferRequest) (violations []*errdetails.BadRequest_FieldViolation) {
	if _, err := val.ValidateAccountID(req.GetFromAccount()); err != nil {
		violations = append(violations, fieldViolation("from_account", err))
	}
	if _, err := val.ValidateAccountID(req.GetToAccount()); err != nil {
		violations = append(violations, fieldViolation("to_account", err))
	}
	if err := val.ValidateCurrency(req.GetCurrency()); err != nil {
		violations = append(violations, fieldViolation("currency", err))
	}
	if _, err := val.ValidateAmountString(req.GetAmount(), req.GetCurrency()); err != nil {
		violations = append(violations, fieldViolation("amount", err))
	}
	if _, err := val.ValidateUUID(req.GetTransactionId()); err != nil {
		violations = append(violations, fieldViolation("transaction_id", err))
	}
	return violations
}
