package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Quantity is an amount as the Zerion API sends it. Int and Decimals are
// exact; Float is for display and is never added up here.
type Quantity struct {
	Int      string  `json:"int"`
	Decimals int     `json:"decimals"`
	Float    float64 `json:"float"`
}

type FungibleInfo struct {
	ID     string `json:"id"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
}

type Transfer struct {
	FungibleInfo *FungibleInfo `json:"fungible_info"` // nil for NFTs
	Direction    string        `json:"direction"`     // in, out or self
	Quantity     Quantity      `json:"quantity"`
	Sender       string        `json:"sender"`
	Recipient    string        `json:"recipient"`
}

type Fee struct {
	FungibleInfo *FungibleInfo `json:"fungible_info"`
	Quantity     Quantity      `json:"quantity"`
}

type Transaction struct {
	ID         string `json:"id"`
	Attributes struct {
		OperationType string     `json:"operation_type"`
		Hash          string     `json:"hash"`
		MinedAt       time.Time  `json:"mined_at"`
		SentFrom      string     `json:"sent_from"`
		Status        string     `json:"status"` // confirmed, failed or pending
		Fee           *Fee       `json:"fee"`
		Transfers     []Transfer `json:"transfers"`
	} `json:"attributes"`
	Relationships struct {
		Chain struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"chain"`
	} `json:"relationships"`
}

type page struct {
	Links struct {
		Next string `json:"next"`
	} `json:"links"`
	Data []Transaction `json:"data"`
}

// Client reads a wallet's history from the Zerion API.
type Client struct {
	BaseURL string
	Key     string
	Testnet bool // sends X-Env: testnet, for Sepolia and the other test networks
	HTTP    *http.Client
	Backoff time.Duration // first wait after a 429; doubles each retry
}

// Package defaults, so tests can point run at a fake API.
var (
	defaultBaseURL = "https://api.zerion.io"
	defaultBackoff = 2 * time.Second
)

func NewClient(key string, testnet bool) *Client {
	return &Client{
		BaseURL: defaultBaseURL,
		Key:     key,
		Testnet: testnet,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		Backoff: defaultBackoff,
	}
}

// Transactions returns every transaction of address mined up to and
// including until, following the API's page cursor to the end.
func (c *Client) Transactions(ctx context.Context, address, chain string, until time.Time) ([]Transaction, error) {
	q := url.Values{}
	q.Set("currency", "usd")
	q.Set("page[size]", "100")
	q.Set("filter[trash]", "no_filter") // a balance counts spam tokens too
	q.Set("filter[max_mined_at]", strconv.FormatInt(until.UnixMilli(), 10))
	if chain != "" {
		q.Set("filter[chain_ids]", chain)
	}
	next := c.BaseURL + "/v1/wallets/" + url.PathEscape(address) + "/transactions/?" + q.Encode()

	var all []Transaction
	for next != "" {
		var p page
		if err := c.get(ctx, next, &p); err != nil {
			return nil, err
		}
		all = append(all, p.Data...)
		next = p.Links.Next
	}
	return all, nil
}

func (c *Client) get(ctx context.Context, u string, into any) error {
	wait := c.Backoff
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.SetBasicAuth(c.Key, "") // the key is the username; the password is empty
		req.Header.Set("Accept", "application/json")
		if c.Testnet {
			req.Header.Set("X-Env", "testnet")
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt < 5 {
			resp.Body.Close()
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return ctx.Err()
			}
			wait *= 2
			continue
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("zerion: %s for %s", resp.Status, req.URL.Path)
		}
		return json.NewDecoder(resp.Body).Decode(into)
	}
}
