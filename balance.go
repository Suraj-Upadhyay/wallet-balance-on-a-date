package main

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// Balance is one token's balance, held as an exact integer of its
// smallest unit (wei for ETH, 10^-6 USDC for USDC).
type Balance struct {
	ID       string
	Symbol   string
	Decimals int
	Units    *big.Int
}

// String writes Units with the decimal point put back, exactly.
func (b Balance) String() string {
	return formatUnits(b.Units, b.Decimals)
}

// Balances replays txs and returns every token's balance for address at
// the end of until. Amounts are added as integers, never as floats: float
// error grows with every transfer, and a ledger must add up to the unit.
//
//   - A transfer in adds, out subtracts, self leaves the balance alone.
//   - The wallet pays the fee of every transaction it sent, failed ones too.
//   - Pending transactions and anything mined after until are skipped.
func Balances(address string, txs []Transaction, until time.Time) ([]Balance, error) {
	byID := map[string]*Balance{}
	add := func(f *FungibleInfo, q Quantity, sign int) error {
		if f == nil { // an NFT: not a fungible balance
			return nil
		}
		n, ok := new(big.Int).SetString(q.Int, 10)
		if !ok {
			return fmt.Errorf("token %s: amount %q is not an integer", f.Symbol, q.Int)
		}
		b := byID[f.ID]
		if b == nil {
			b = &Balance{ID: f.ID, Symbol: f.Symbol, Decimals: q.Decimals, Units: new(big.Int)}
			byID[f.ID] = b
		}
		if q.Decimals != b.Decimals {
			return fmt.Errorf("token %s: decimals changed from %d to %d", f.Symbol, b.Decimals, q.Decimals)
		}
		if sign < 0 {
			n.Neg(n)
		}
		b.Units.Add(b.Units, n)
		return nil
	}

	for _, tx := range txs {
		a := tx.Attributes
		if a.Status == "pending" || a.MinedAt.After(until) {
			continue
		}
		if a.Status != "failed" { // a failed transaction moved nothing
			for _, t := range a.Transfers {
				var err error
				switch t.Direction {
				case "in":
					err = add(t.FungibleInfo, t.Quantity, +1)
				case "out":
					err = add(t.FungibleInfo, t.Quantity, -1)
				}
				if err != nil {
					return nil, fmt.Errorf("transaction %s: %w", a.Hash, err)
				}
			}
		}
		if a.Fee != nil && strings.EqualFold(a.SentFrom, address) {
			if err := add(a.Fee.FungibleInfo, a.Fee.Quantity, -1); err != nil {
				return nil, fmt.Errorf("transaction %s fee: %w", a.Hash, err)
			}
		}
	}

	out := make([]Balance, 0, len(byID))
	for _, b := range byID {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Symbol != out[j].Symbol {
			return out[i].Symbol < out[j].Symbol
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func formatUnits(n *big.Int, decimals int) string {
	neg := n.Sign() < 0
	s := new(big.Int).Abs(n).String()
	if decimals > 0 {
		if len(s) <= decimals {
			s = strings.Repeat("0", decimals-len(s)+1) + s
		}
		whole, frac := s[:len(s)-decimals], strings.TrimRight(s[len(s)-decimals:], "0")
		s = whole
		if frac != "" {
			s += "." + frac
		}
	}
	if neg {
		s = "-" + s
	}
	return s
}
