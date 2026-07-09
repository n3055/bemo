package tools

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// CoinbasePrice represents the Coinbase spot price structure.
type CoinbasePrice struct {
	Data struct {
		Base     string `json:"base"`
		Currency string `json:"currency"`
		Amount   string `json:"amount"`
	} `json:"data"`
}

// FetchBTCPrice queries the Coinbase API for the current spot price of Bitcoin in USD.
func FetchBTCPrice() (string, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("https://api.coinbase.com/v2/prices/BTC-USD/spot")
	if err != nil {
		return "", fmt.Errorf("failed to connect to Coinbase API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Coinbase API returned unexpected status code: %d", resp.StatusCode)
	}

	var res CoinbasePrice
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", fmt.Errorf("failed to decode Coinbase JSON: %w", err)
	}

	if res.Data.Amount == "" {
		return "", fmt.Errorf("empty price received from Coinbase API")
	}

	return res.Data.Amount, nil
}
