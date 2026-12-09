package gapi

import (
	"errors"

	"github.com/codercollo/vaultline/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func fieldViolation(field string, err error) *errdetails.BadRequest_FieldViolation {
	return &errdetails.BadRequest_FieldViolation{
		Field:       field,
		Description: err.Error(),
	}
}

func invalidArgumentError(violations []*errdetails.BadRequest_FieldViolation) error {
	badRequest := &errdetails.BadRequest{FieldViolations: violations}
	st, err := status.New(codes.InvalidArgument, "invalid parameters").WithDetails(badRequest)
	if err != nil {
		return status.Errorf(codes.InvalidArgument, "invalid parameters: %s", err)
	}
	return st.Err()
}

func mapLedgerOrDBError(err error) error {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, db.ErrInsufficientFunds):
		return status.Errorf(codes.FailedPrecondition, "insufficient funds: %s", err)
	case errors.Is(err, db.ErrWalletNotFound), errors.Is(err, pgx.ErrNoRows):
		return status.Errorf(codes.NotFound, "resource not found: %s", err)
	case errors.Is(err, db.ErrUnauthorizedOwner):
		return status.Errorf(codes.PermissionDenied, "permission denied: %s", err)
	case errors.Is(err, db.ErrConflictDifferentPayload):
		return status.Errorf(codes.AlreadyExists, "transaction_id already used with different payload")
	case errors.Is(err, db.ErrInvalidAmount), errors.Is(err, db.ErrCurrencyMismatch), errors.Is(err, db.ErrSameWallet), errors.Is(err, db.ErrWalletInactive):
		return status.Errorf(codes.InvalidArgument, "invalid transfer: %s", err)
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return status.Errorf(codes.AlreadyExists, "duplicate key: %s", pgErr.Message)
		case "23503": // foreign_key_violation
			return status.Errorf(codes.NotFound, "referenced entity not found: %s", pgErr.Message)
		case "23514": // check_violation
			return status.Errorf(codes.FailedPrecondition, "constraint violation: %s", pgErr.Message)
		case "40001", "40P01": // serialization_failure, deadlock_detected
			return status.Errorf(codes.Aborted, "concurrent transaction conflict, retry: %s", pgErr.Message)
		}
	}

	return status.Errorf(codes.Internal, "internal error: %s", err)
}
