package replay

import (
	"context"
	"fmt"

	"github.com/codercollo/vaultline/core"
	"github.com/codercollo/vaultline/db"
)

type WalletMismatch struct {
	WalletID        int64  `json:"wallet_id"`
	Owner           string `json:"owner"`
	Currency        string `json:"currency"`
	ExpectedBalance int64  `json:"expected_balance"`
	ActualBalance   int64  `json:"actual_balance"`
	ExpectedVersion int64  `json:"expected_version"`
	ActualVersion   int64  `json:"actual_version"`
}

type CurrencySumInvariant struct {
	Currency      string `json:"currency"`
	ReplayedTotal int64  `json:"replayed_total"`
	LiveTotal     int64  `json:"live_total"`
	Balanced      bool   `json:"balanced"`
}

type VerificationReport struct {
	LastSeq            int64                  `json:"last_seq"`
	CheckedWallets     int                    `json:"checked_wallets"`
	Mismatches         []WalletMismatch       `json:"mismatches"`
	CurrencyInvariants []CurrencySumInvariant `json:"currency_invariants"`
	OK                 bool                   `json:"ok"`
}

type Verifier struct {
	store  db.Store
	engine *Engine
}

func NewVerifier(store db.Store, engine *Engine) *Verifier {
	if engine == nil {
		engine = NewEngine(store, nil)
	}
	return &Verifier{
		store:  store,
		engine: engine,
	}
}

func (v *Verifier) Verify(ctx context.Context) (VerificationReport, error) {
	replayedState, lastSeq, err := v.engine.ReplayAll(ctx)
	if err != nil {
		return VerificationReport{}, fmt.Errorf("replay all for verification: %w", err)
	}

	events, err := v.store.ListEventsAfterSeq(ctx, 0)
	if err != nil {
		return VerificationReport{}, fmt.Errorf("list events for verification: %w", err)
	}

	// Build baseline state from events if wallets were not pre-seeded in replayedState
	derived := core.NewState()
	seenWalletIDs := make(map[int64]struct{})
	for _, ev := range events {
		seenWalletIDs[ev.WalletID] = struct{}{}
		if _, exists := derived.Wallets[ev.WalletID]; !exists {
			w, wErr := v.store.GetWallet(ctx, ev.WalletID)
			if wErr == nil {
				derived.Wallets[w.ID] = core.WalletView{
					ID:       w.ID,
					Owner:    w.Owner,
					Currency: w.Currency,
					Balance:  0,
					Version:  0,
					Status:   core.WalletStatus(w.Status),
				}
			}
		}
		derived, err = core.Apply(derived, toCoreEvent(ev))
		if err != nil {
			return VerificationReport{}, fmt.Errorf("derive state seq %d: %w", ev.Seq, err)
		}
	}

	if len(replayedState.Wallets) == 0 && len(derived.Wallets) > 0 {
		replayedState = derived
	}

	report := VerificationReport{
		LastSeq:    lastSeq,
		Mismatches: make([]WalletMismatch, 0),
		OK:         true,
	}

	replayedByCurrency := make(map[string]int64)
	liveByCurrency := make(map[string]int64)

	for walletID := range seenWalletIDs {
		liveWallet, wErr := v.store.GetWallet(ctx, walletID)
		if wErr != nil {
			return VerificationReport{}, fmt.Errorf("get live wallet %d: %w", walletID, wErr)
		}
		report.CheckedWallets++

		rw, ok := replayedState.Wallets[walletID]
		expectedBal := int64(0)
		expectedVer := int64(0)
		if ok {
			expectedBal = rw.Balance
			expectedVer = rw.Version
		}

		replayedByCurrency[liveWallet.Currency] += expectedBal
		liveByCurrency[liveWallet.Currency] += liveWallet.Balance

		if expectedBal != liveWallet.Balance || expectedVer != liveWallet.Version {
			report.OK = false
			report.Mismatches = append(report.Mismatches, WalletMismatch{
				WalletID:        liveWallet.ID,
				Owner:           liveWallet.Owner,
				Currency:        liveWallet.Currency,
				ExpectedBalance: expectedBal,
				ActualBalance:   liveWallet.Balance,
				ExpectedVersion: expectedVer,
				ActualVersion:   liveWallet.Version,
			})
		}
	}

	for curr, repSum := range replayedByCurrency {
		liveSum := liveByCurrency[curr]
		balanced := repSum == liveSum && len(report.Mismatches) == 0
		if repSum != liveSum {
			report.OK = false
		}
		report.CurrencyInvariants = append(report.CurrencyInvariants, CurrencySumInvariant{
			Currency:      curr,
			ReplayedTotal: repSum,
			LiveTotal:     liveSum,
			Balanced:      balanced,
		})
	}

	return report, nil
}
