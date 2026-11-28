package main

import (
	"fmt"
	"log"

	"backtest-idax/engine"
	"github.com/MinatoAka/go-utils/currency"
	utilsjson "github.com/MinatoAka/go-utils/json"
)

func main() {
	// ==========================================
	// KONFIGURASI BACKTEST (UBAH DI SINI)
	// ==========================================
	pair := "ethidr"             // Pair Indodax
	daysBack := 730              // 2 tahun
	initialCapital := 100000.0   // Modal 100.000 IDR
	takeProfitPct := 0.015       // TP 1.5% (Minimal 0.64% agar tidak rugi fee)
	positionSizePct := 0.25      // 25% modal per trade
	// ==========================================

	fmt.Printf("🚀 Memulai Backtest EMA Trend + TP (1D) | Go 1.26\n")
	fmt.Printf("Pair: %s | Periode: %d hari | Modal: %s\n", 
		pair, daysBack, currency.FormatRupiah(initialCapital))
	
	// FIX: Gunakan %% untuk mencetak tanda persen literal
	fmt.Printf("Fee BUY: 0.2111%% | Fee SELL: 0.4211%% (Indodax Taker)\n")
	fmt.Printf("TP: %.2f%% | Position Size: %.0f%% per trade\n\n", 
		takeProfitPct*100, positionSizePct*100)

	eng := engine.NewBacktestEngine(pair, daysBack, initialCapital)
	eng.TakeProfitPct = takeProfitPct
	eng.PositionSizePct = positionSizePct

	result, err := eng.Run()
	if err != nil {
		log.Fatalf("❌ Backtest gagal: %v", err)
	}

	fmt.Println("📊 HASIL BACKTEST")
	fmt.Printf("Modal Awal    : %s\n", currency.FormatRupiah(result.InitialCapital))
	fmt.Printf("Modal Akhir   : %s\n", currency.FormatRupiah(result.FinalCapital))
	fmt.Printf("Total Return  : %.2f%%\n", result.TotalReturnPct)
	fmt.Printf("Total Trade   : %d kali\n", result.TotalTrades)
	fmt.Printf("Win Rate      : %.2f%%\n", result.WinRate)

	outputFile := fmt.Sprintf("backtest_%s_%dhari_tp%.1f_ps%.0f.json", 
		pair, daysBack, takeProfitPct*100, positionSizePct*100)
	err = utilsjson.WritePretty(outputFile, result)
	if err != nil {
		log.Fatalf("❌ Gagal menyimpan hasil ke JSON: %v", err)
	}

	fmt.Printf("\n✅ Detail trade berhasil disimpan ke: %s\n", outputFile)
}
