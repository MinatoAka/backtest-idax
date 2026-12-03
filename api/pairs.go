package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// PairInfo adalah satu baris dari endpoint /api/pairs Indodax.
type PairInfo struct {
	ID                string `json:"id"`
	Symbol            string `json:"symbol"`
	BaseCurrency      string `json:"base_currency"`
	TradedCurrency    string `json:"traded_currency"`
	Description       string `json:"description"`
	IsMaintenance     int    `json:"is_maintenance"`
	IsMarketSuspended int    `json:"is_market_suspended"`
}

// Active menandakan pair bisa dipakai (tidak maintenance / suspended).
func (p PairInfo) Active() bool {
	return p.IsMaintenance == 0 && p.IsMarketSuspended == 0
}

// FetchPairs mengambil daftar pair dari Indodax.
func FetchPairs() ([]PairInfo, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get("https://indodax.com/api/pairs")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		limit := len(body)
		if limit > 100 {
			limit = 100
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body[:limit]))
	}

	var raw []PairInfo
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	pairs := make([]PairInfo, 0, len(raw))
	for _, p := range raw {
		if strings.TrimSpace(p.ID) == "" {
			continue
		}
		pairs = append(pairs, p)
	}
	return pairs, nil
}
