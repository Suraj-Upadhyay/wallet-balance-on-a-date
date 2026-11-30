package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A fake Zerion API: two pages, a 429 before the second, and the response
// shape from the API reference.
func fakeZerion(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if user, pass, ok := r.BasicAuth(); !ok || user != "test-key" || pass != "" {
			t.Errorf("auth = %q %q %v, want the key as the username and no password", user, pass, ok)
		}
		if r.Header.Get("X-Env") != "testnet" {
			t.Errorf("X-Env = %q, want testnet", r.Header.Get("X-Env"))
		}
		if !strings.HasPrefix(r.URL.Path, "/v1/wallets/"+me+"/transactions/") {
			t.Errorf("path = %s", r.URL.Path)
		}
		switch r.URL.Query().Get("page[after]") {
		case "":
			if got := r.URL.Query().Get("filter[max_mined_at]"); got != fmt.Sprint(eod.UnixMilli()) {
				t.Errorf("max_mined_at = %s, want %d", got, eod.UnixMilli())
			}
			fmt.Fprintf(w, `{"links":{"next":%q},"data":[%s]}`, srv.URL+"/v1/wallets/"+me+"/transactions/?page%5Bafter%5D=c2", ethIn)
		case "c2":
			if n == 2 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			fmt.Fprintf(w, `{"links":{},"data":[%s]}`, ethOut)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

const ethIn = `{"type":"transactions","id":"a","attributes":{"operation_type":"receive","hash":"0xa",
 "mined_at":"2026-11-30T10:00:00+00:00","sent_from":"0xfaucet","status":"confirmed",
 "fee":{"fungible_info":{"id":"eth","symbol":"ETH"},"quantity":{"int":"21000000000000","decimals":18,"float":0.000021,"numeric":"0.000021"}},
 "transfers":[{"fungible_info":{"id":"eth","symbol":"ETH"},"direction":"in",
  "quantity":{"int":"100000000000000000","decimals":18,"float":0.1,"numeric":"0.1"},"sender":"0xfaucet","recipient":"` + me + `"}]},
 "relationships":{"chain":{"data":{"type":"chains","id":"sepolia"}}}}`

const ethOut = `{"type":"transactions","id":"b","attributes":{"operation_type":"send","hash":"0xb",
 "mined_at":"2026-11-30T11:00:00+00:00","sent_from":"` + me + `","status":"confirmed",
 "fee":{"fungible_info":{"id":"eth","symbol":"ETH"},"quantity":{"int":"21000000000000","decimals":18,"float":0.000021,"numeric":"0.000021"}},
 "transfers":[{"fungible_info":{"id":"eth","symbol":"ETH"},"direction":"out",
  "quantity":{"int":"10000000000000000","decimals":18,"float":0.01,"numeric":"0.01"},"sender":"` + me + `","recipient":"0xfriend"}]},
 "relationships":{"chain":{"data":{"type":"chains","id":"sepolia"}}}}`

func TestClientFollowsPagesAndRetries(t *testing.T) {
	srv, calls := fakeZerion(t)
	c := NewClient("test-key", true)
	c.BaseURL, c.Backoff = srv.URL, time.Millisecond

	txs, err := c.Transactions(context.Background(), me, "", eod)
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 || calls.Load() != 3 {
		t.Fatalf("got %d transactions in %d calls, want 2 in 3 (one 429)", len(txs), calls.Load())
	}
	if txs[0].Relationships.Chain.Data.ID != "sepolia" {
		t.Errorf("chain = %q", txs[0].Relationships.Chain.Data.ID)
	}
	bs, err := Balances(me, txs, eod)
	if err != nil {
		t.Fatal(err)
	}
	// 0.1 in, 0.01 out, one fee of 0.000021 (the faucet paid the other).
	if got := balanceOf(t, bs, "eth"); got != "0.089979" {
		t.Errorf("ETH = %s, want 0.089979", got)
	}
}

func TestRunPrintsTable(t *testing.T) {
	srv, _ := fakeZerion(t)
	t.Setenv("ZERION_API_KEY", "test-key")
	defaultBaseURL = srv.URL
	defaultBackoff = time.Millisecond
	t.Cleanup(func() { defaultBaseURL, defaultBackoff = "https://api.zerion.io", 2*time.Second })

	var out bytes.Buffer
	if err := run(context.Background(), []string{"-testnet", "-date", "2026-11-30", me}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "ETH    0.089979  eth") {
		t.Errorf("output:\n%s", out.String())
	}
}
