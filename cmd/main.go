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
	pair := "ethidr"           // Format: tanpa underscore, lowercase
	daysBack := 365            // 1 tahun = 365 hari
	initialCapital := 100000.0 // Modal 100.000 IDR
	takeProfitPct := 0.05      // Take Profit 5% dari harga beli (ubah ke 0.03 untuk 3%)
	// ==========================================

	fmt.Printf("🚀 Memulai Backtest EMA Trend + TP (1D) | Go 1.26\n")
	fmt.Printf("Pair: %s | Periode: %d hari | Modal: %s | TP: %.1f%%\n\n",
		pair, daysBack, currency.FormatRupiah(initialCapital), takeProfitPct*100)

	eng := engine.NewBacktestEngine(pair, daysBack, initialCapital)
	eng.TakeProfitPct = takeProfitPct // Override default TP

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

	outputFile := fmt.Sprintf("backtest_%s_%dhari_tp%.0f.json", pair, daysBack, takeProfitPct*100)
	err = utilsjson.WritePretty(outputFile, result)
	if err != nil {
		log.Fatalf("❌ Gagal menyimpan hasil ke JSON: %v", err)
	}

	fmt.Printf("\n✅ Detail trade berhasil disimpan ke: %s\n", outputFile)
}
