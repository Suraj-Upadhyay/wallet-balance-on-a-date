// Command wallet-balance-on-a-date prints a wallet's token balances at the
// end of a given day (UTC), rebuilt from its transaction history on the
// Zerion API.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "wallet-balance-on-a-date:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, w io.Writer) error {
	fs := flag.NewFlagSet("wallet-balance-on-a-date", flag.ContinueOnError)
	date := fs.String("date", time.Now().UTC().Format(time.DateOnly), "the day, YYYY-MM-DD (UTC); balances are as of its end")
	token := fs.String("token", "", "only this token, by its Zerion fungible id (shown in the output)")
	chain := fs.String("chain", "", "only this chain, by Zerion chain id (ethereum, base, ...)")
	testnet := fs.Bool("testnet", false, "read test networks such as Sepolia")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: ZERION_API_KEY=... wallet-balance-on-a-date [flags] <address>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fmt.Errorf("want one wallet address")
	}
	address := fs.Arg(0)
	key := os.Getenv("ZERION_API_KEY")
	if key == "" {
		return fmt.Errorf("set ZERION_API_KEY (from the Zerion dashboard)")
	}
	day, err := time.Parse(time.DateOnly, *date)
	if err != nil {
		return fmt.Errorf("-date: %w", err)
	}
	until := day.Add(24*time.Hour - time.Millisecond)

	txs, err := NewClient(key, *testnet).Transactions(ctx, address, *chain, until)
	if err != nil {
		return err
	}
	balances, err := Balances(address, txs, until)
	if err != nil {
		return err
	}

	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "balances of %s at the end of %s UTC, from %d transactions\n\n", address, *date, len(txs))
	fmt.Fprintln(tw, "TOKEN\tBALANCE\tFUNGIBLE ID")
	for _, b := range balances {
		if *token != "" && b.ID != *token {
			continue
		}
		if b.Units.Sign() == 0 && *token == "" {
			continue
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", b.Symbol, b, b.ID)
	}
	return tw.Flush()
}
