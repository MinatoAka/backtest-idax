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
	// CapitalIDR adalah nominal modal (gross, sebelum fee) yang dialokasikan
	// untuk order BUY. Kosong untuk order SELL.
	CapitalIDR float64 `json:"capital_idr,omitempty"`
	Reason     string  `json:"reason,omitempty"`
}

// RoundTrip merepresentasikan satu siklus BUY -> exit (TP/SL).
// MFE/MAE dihitung dari harga entry sampai candle sinyal exit, memakai
// High/Low harian selama posisi dipegang.
type RoundTrip struct {
	ID              int     `json:"id"`
	EntryDate       string  `json:"entry_date"`
	ExitDate        string  `json:"exit_date"`
	EntryPrice      float64 `json:"entry_price"`
	ExitPrice       float64 `json:"exit_price"`
	Amount          float64 `json:"amount"`
	EntryCapitalIDR float64 `json:"entry_capital_idr"`
	HoldingDays     int     `json:"holding_days"`
	ReturnPct       float64 `json:"return_pct"`
	MFEPct          float64 `json:"mfe_pct"`
	MAEPct          float64 `json:"mae_pct"`
	TotalFee        float64 `json:"total_fee"`
	ExitReason      string  `json:"exit_reason"`
}

// OpenPosition merepresentasikan aset yang masih dipegang di akhir periode.
type OpenPosition struct {
	Side             string  `json:"side"`
	Date             string  `json:"date"`
	EntryPrice       float64 `json:"entry_price"`
	Amount           float64 `json:"amount"`
	EntryCapitalIDR  float64 `json:"entry_capital_idr"`
	EntryFee         float64 `json:"entry_fee"`
	CurrentPrice     float64 `json:"current_price"`
	CurrentValueIDR  float64 `json:"current_value_idr"`
	EstimatedExitFee float64 `json:"estimated_exit_fee"`
	NetValueIDR      float64 `json:"net_value_idr"`
	UnrealizedPnlIDR float64 `json:"unrealized_pnl_idr"`
	UnrealizedPct    float64 `json:"unrealized_pct"`
	HoldingDays      int     `json:"holding_days"`
	MFEPct           float64 `json:"mfe_pct"`
	MAEPct           float64 `json:"mae_pct"`
}

type BacktestResult struct {
	Pair      string `json:"pair"`
	DaysBack  int    `json:"days_back"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	DataRows  int    `json:"data_rows"`

	InitialCapital   float64 `json:"initial_capital"`
	FinalCapital     float64 `json:"final_capital"`
	TotalReturnPct   float64 `json:"total_return_pct"`
	BuyHoldReturnPct float64 `json:"buy_hold_return_pct"`

	TotalTrades    int     `json:"total_trades"`
	ClosedTrades   int     `json:"closed_trades"`
	WinningTrades  int     `json:"winning_trades"`
	WinRate        float64 `json:"win_rate"`
	TotalFees      float64 `json:"total_fees"`
	MaxDrawdownPct float64 `json:"max_drawdown_pct"`

	// Kualitas entry (BUY), dihitung dari semua entry termasuk yang masih open.
	EntriesCount    int     `json:"entries_count"`
	AvgMFEPct       float64 `json:"avg_mfe_pct"`
	AvgMAEPct       float64 `json:"avg_mae_pct"`
	AvgHoldingDays  float64 `json:"avg_holding_days"`
	AvgTimeToTPDays float64 `json:"avg_time_to_tp_days"`

	// Nominal modal yang dialokasikan per entry (IDR, gross sebelum fee).
	EntryCapitalAvgIDR   float64 `json:"entry_capital_avg_idr"`
	EntryCapitalMinIDR   float64 `json:"entry_capital_min_idr"`
	EntryCapitalMaxIDR   float64 `json:"entry_capital_max_idr"`
	EntryCapitalTotalIDR float64 `json:"entry_capital_total_idr"`

	TakeProfitPct   float64 `json:"take_profit_pct"`
	StopLossPct     float64 `json:"stop_loss_pct"`
	PositionSizePct float64 `json:"position_size_pct"`
	BuyFeeRate      float64 `json:"buy_fee_rate"`
	SellFeeRate     float64 `json:"sell_fee_rate"`

	Trades       []Trade       `json:"trades"`
	RoundTrips   []RoundTrip   `json:"round_trips"`
	OpenPosition *OpenPosition `json:"open_position,omitempty"`
}
