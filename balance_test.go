package main

import (
	"math/big"
	"testing"
	"time"
)

const me = "0xAbC0000000000000000000000000000000000001"

var (
	eth  = &FungibleInfo{ID: "eth", Symbol: "ETH"}
	usdc = &FungibleInfo{ID: "usdc-id", Symbol: "USDC"}
	day  = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	eod  = day.Add(24*time.Hour - time.Millisecond)
)

func q(n string, d int) Quantity { return Quantity{Int: n, Decimals: d} }

func tx(hash, status string, at time.Time, from string, fee *Fee, ts ...Transfer) Transaction {
	var t Transaction
	t.Attributes.Hash = hash
	t.Attributes.Status = status
	t.Attributes.MinedAt = at
	t.Attributes.SentFrom = from
	t.Attributes.Fee = fee
	t.Attributes.Transfers = ts
	return t
}

func balanceOf(t *testing.T, bs []Balance, id string) string {
	t.Helper()
	for _, b := range bs {
		if b.ID == id {
			return b.String()
		}
	}
	return "absent"
}

func TestBalances(t *testing.T) {
	fee := &Fee{FungibleInfo: eth, Quantity: q("21000000000000", 18)} // 0.000021 ETH
	txs := []Transaction{
		// Receive 1 ETH from someone else: they pay the fee, not us.
		tx("0x1", "confirmed", day.Add(time.Hour), "0xother", fee,
			Transfer{FungibleInfo: eth, Direction: "in", Quantity: q("1000000000000000000", 18)}),
		// Send 0.25 ETH: out, plus our fee.
		tx("0x2", "confirmed", day.Add(2*time.Hour), me, fee,
			Transfer{FungibleInfo: eth, Direction: "out", Quantity: q("250000000000000000", 18)}),
		// A swap is one transaction with two transfers: 0.5 ETH out, 1,234.56 USDC in.
		tx("0x3", "confirmed", day.Add(3*time.Hour), me, fee,
			Transfer{FungibleInfo: eth, Direction: "out", Quantity: q("500000000000000000", 18)},
			Transfer{FungibleInfo: usdc, Direction: "in", Quantity: q("1234560000", 6)}),
		// Sending to yourself moves nothing but still costs the fee.
		tx("0x4", "confirmed", day.Add(4*time.Hour), me, fee,
			Transfer{FungibleInfo: usdc, Direction: "self", Quantity: q("1000000", 6)}),
		// A failed send moves nothing, and the fee is still paid.
		tx("0x5", "failed", day.Add(5*time.Hour), me, fee,
			Transfer{FungibleInfo: usdc, Direction: "out", Quantity: q("1000000000", 6)}),
		// Pending, and mined the next day: neither counts.
		tx("0x6", "pending", day.Add(6*time.Hour), me, fee,
			Transfer{FungibleInfo: usdc, Direction: "out", Quantity: q("1", 6)}),
		tx("0x7", "confirmed", day.Add(25*time.Hour), me, fee,
			Transfer{FungibleInfo: usdc, Direction: "out", Quantity: q("1", 6)}),
		// An NFT has no fungible info and no fungible balance.
		tx("0x8", "confirmed", day.Add(7*time.Hour), "0xother", nil,
			Transfer{Direction: "in", Quantity: q("1", 0)}),
	}

	bs, err := Balances(me, txs, eod)
	if err != nil {
		t.Fatal(err)
	}
	// 1 - 0.25 - 0.5 - 4 fees of 0.000021 = 0.249916
	if got := balanceOf(t, bs, "eth"); got != "0.249916" {
		t.Errorf("ETH = %s, want 0.249916", got)
	}
	if got := balanceOf(t, bs, "usdc-id"); got != "1234.56" {
		t.Errorf("USDC = %s, want 1234.56", got)
	}
}

func TestSenderMatchIgnoresCase(t *testing.T) {
	fee := &Fee{FungibleInfo: eth, Quantity: q("5", 18)}
	bs, err := Balances(me, []Transaction{tx("0x1", "confirmed", day, "0xabc0000000000000000000000000000000000001", fee)}, eod)
	if err != nil {
		t.Fatal(err)
	}
	if got := balanceOf(t, bs, "eth"); got != "-0.000000000000000005" {
		t.Errorf("ETH = %s, want the fee taken", got)
	}
}

// Ten thousand transfers of 0.1 add to exactly 1000 as integers. Added as
// float64 they do not, which is why the tool never touches Quantity.Float.
func TestIntegersDoNotDrift(t *testing.T) {
	var txs []Transaction
	var f float64
	for i := 0; i < 10000; i++ {
		txs = append(txs, tx("0x", "confirmed", day, "0xother", nil,
			Transfer{FungibleInfo: usdc, Direction: "in", Quantity: Quantity{Int: "100000", Decimals: 6, Float: 0.1}}))
		f += 0.1
	}
	bs, err := Balances(me, txs, eod)
	if err != nil {
		t.Fatal(err)
	}
	if got := balanceOf(t, bs, "usdc-id"); got != "1000" {
		t.Errorf("USDC = %s, want 1000", got)
	}
	if f == 1000 {
		t.Errorf("float64 sum came out exact; the example no longer shows drift")
	}
}

func TestBadAmount(t *testing.T) {
	_, err := Balances(me, []Transaction{tx("0x1", "confirmed", day, "0xother", nil,
		Transfer{FungibleInfo: usdc, Direction: "in", Quantity: q("1.5", 6)})}, eod)
	if err == nil {
		t.Fatal("want an error for a non-integer amount")
	}
}

func TestFormatUnits(t *testing.T) {
	for _, c := range []struct {
		n    string
		d    int
		want string
	}{
		{"0", 18, "0"},
		{"1", 18, "0.000000000000000001"},
		{"1000000000000000000", 18, "1"},
		{"1234560000", 6, "1234.56"},
		{"-250000", 6, "-0.25"},
		{"42", 0, "42"},
		{"115792089237316195423570985008687907853269984665640564039457584007913129639935", 18,
			"115792089237316195423570985008687907853269984665640564039457.584007913129639935"},
	} {
		n, _ := new(big.Int).SetString(c.n, 10)
		if got := formatUnits(n, c.d); got != c.want {
			t.Errorf("formatUnits(%s, %d) = %s, want %s", c.n, c.d, got, c.want)
		}
	}
}
