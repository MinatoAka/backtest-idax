package domain

type Side string

const (
	SideBuy  Side = "BUY"
	SideSell Side = "SELL"
)

type Trade struct {
	ID         int     `json:"id"`
	Side       Side    `json:"side"`
	Date       string  `json:"date"`
	Price      float64 `json:"price"`
	Amount     float64 `json:"amount"`
	Fee        float64 `json:"fee"`
	TotalValue float64 `json:"total_value"`
}

// OpenPosition merepresentasikan aset yang masih dipegang di akhir periode
type OpenPosition struct {
	Side           string  `json:"side"`
	Date           string  `json:"date"`
	EntryPrice     float64 `json:"entry_price"`
	Amount         float64 `json:"amount"`
	CurrentPrice   float64 `json:"current_price"`
	CurrentValueIDR float64 `json:"current_value_idr"` // BARU: Valuasi saat ini dalam Rupiah
}

type BacktestResult struct {
	Pair           string        `json:"pair"`
	DaysBack       int           `json:"days_back"`
	InitialCapital float64       `json:"initial_capital"`
	FinalCapital   float64       `json:"final_capital"`
	TotalReturnPct float64       `json:"total_return_pct"`
	TotalTrades    int           `json:"total_trades"`
	WinRate        float64       `json:"win_rate"`
	Trades         []Trade       `json:"trades"`
	OpenPosition   *OpenPosition `json:"open_position,omitempty"`
}
