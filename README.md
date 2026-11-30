# wallet-balance-on-a-date

What did this wallet hold at the end of a given day? This small Go tool answers that by replaying the wallet's history from the [Zerion API](https://developers.zerion.io) transactions endpoint, the same way an accounting ledger answers "balance on a date": start from nothing, apply every entry up to the date, add exactly.

```
$ export ZERION_API_KEY=zk_...        # from the Zerion dashboard
$ go run github.com/Suraj-Upadhyay/wallet-balance-on-a-date@latest -date 2026-11-30 0xYourWallet
balances of 0xYourWallet at the end of 2026-11-30 UTC, from 42 transactions

TOKEN  BALANCE   FUNGIBLE ID
ETH    0.089979  eth
USDC   1234.56   ...
```

| Flag | Meaning |
| --- | --- |
| `-date YYYY-MM-DD` | the day; balances are as of 23:59:59.999 UTC. Defaults to today. |
| `-token <id>` | only this token, by the fungible id shown in the output |
| `-chain <id>` | only this chain (`ethereum`, `base`, ...) |
| `-testnet` | read test networks such as Sepolia (sends `X-Env: testnet`) |

## How it adds up

- **Integers, never floats.** Zerion sends every amount as `quantity.int`, an exact integer string in the token's smallest unit, with `decimals` beside it and a `float` for display. The tool adds the integers with `math/big` and only puts the decimal point back when printing. Adding floats drifts: ten thousand transfers of 0.1 don't sum to 1000 in `float64`, and `TestIntegersDoNotDrift` shows it.
- **Transfers carry the movement.** `in` adds and `out` subtracts. `self` changes nothing. A swap is one transaction with several transfers, so it lands correctly without special cases.
- **Fees are paid by the sender.** The fee comes off the native token when `sent_from` is this wallet. That includes failed transactions, which move nothing but still burn gas.
- **Only settled history counts.** Pending transactions and anything mined after the date are skipped. The API is asked for history up to the date only (`filter[max_mined_at]`), and every page is read via `links.next`. A `429` backs off and retries.
- **Nothing is filtered as spam** (`filter[trash]=no_filter`), because a balance is a balance.

## Limits

- **Rebasing tokens** (stETH and the like) change balances without a transfer, so replayed history under-counts them. Positions from `/v1/wallets/{address}/positions/` are the right source for those.
- **Completeness:** the result is only as complete as the API's transaction history for the wallet and chains it indexes.
- **NFTs** are ignored. This tool is about fungible balances.

## Test

```
go test -race ./...
```

The tests run against a fake API server that returns the response shape from Zerion's API reference. They need no key and no network.
