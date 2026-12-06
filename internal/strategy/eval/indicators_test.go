package eval

import (
	"math"
	"testing"
)

const tolerance = 0.01

func assertTail(t *testing.T, got []float64, want []float64) {
	t.Helper()
	tail := got[len(got)-len(want):]
	for i := range want {
		if math.Abs(tail[i]-want[i]) > tolerance {
			t.Fatalf("index %d: got %.4f want %.4f (tail %v)", len(got)-len(want)+i, tail[i], want[i], tail)
		}
	}
}

func assertWarmup(t *testing.T, got []float64, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if !math.IsNaN(got[i]) {
			t.Fatalf("index %d should be warmup NaN, got %v", i, got[i])
		}
	}
	if math.IsNaN(got[n]) {
		t.Fatalf("index %d should be the first value", n)
	}
}

// StockCharts "Moving Averages" 10-day example.
var emaSeries = []float64{22.27, 22.19, 22.08, 22.17, 22.18, 22.13, 22.23, 22.43, 22.24, 22.29, 22.15, 22.39, 22.38, 22.61, 23.36}

func TestSMA(t *testing.T) {
	got := SMA(emaSeries, 10)
	assertWarmup(t, got, 9)
	assertTail(t, got, []float64{22.22, 22.21, 22.23, 22.26, 22.30, 22.42})
}

func TestEMA(t *testing.T) {
	got := EMA(emaSeries, 10)
	assertWarmup(t, got, 9)
	assertTail(t, got, []float64{22.22, 22.21, 22.24, 22.27, 22.33, 22.52})
}

// StockCharts RSI(14) example; StockCharts rounds intermediates (70.53), TA-Lib's unrounded values are used.
func TestRSI(t *testing.T) {
	closes := []float64{44.34, 44.09, 44.15, 43.61, 44.33, 44.83, 45.10, 45.42, 45.84, 46.08, 45.89, 46.03, 45.61, 46.28, 46.28, 46.00, 46.03, 46.41, 46.22}
	got := RSI(closes, 14)
	assertWarmup(t, got, 14)
	assertTail(t, got, []float64{70.46, 66.25, 66.48, 69.35, 66.29})
}

func TestRSIFlatSeriesIsNeutral(t *testing.T) {
	got := RSI([]float64{5, 5, 5, 5}, 3)
	if got[3] != 50 {
		t.Fatalf("got %v", got)
	}
}

func TestRSIAllGainsIs100(t *testing.T) {
	got := RSI([]float64{1, 2, 3, 4}, 3)
	if got[3] != 100 {
		t.Fatalf("got %v", got)
	}
}

func TestATR(t *testing.T) {
	high := []float64{10, 11, 15, 12}
	low := []float64{8, 9, 13, 9}
	closes := []float64{9, 10, 14, 10}
	got := ATR(high, low, closes, 3)
	assertWarmup(t, got, 2)
	assertTail(t, got, []float64{3, 11.0 / 3})
}

// On a linear series a seeded EMA lags by exactly (n-1)/2, so MACD(12,26) settles at 7.
func TestMACDOnLinearSeries(t *testing.T) {
	series := make([]float64, 60)
	for i := range series {
		series[i] = float64(i)
	}
	line, signal, hist := MACD(series, 12, 26, 9)
	assertWarmup(t, line, 25)
	assertWarmup(t, signal, 33)
	assertTail(t, line, []float64{7, 7})
	assertTail(t, signal, []float64{7, 7})
	assertTail(t, hist, []float64{0, 0})
}

func TestBollinger(t *testing.T) {
	middle, upper, lower := Bollinger([]float64{1, 2, 3, 4, 5}, 5, 2)
	assertWarmup(t, middle, 4)
	assertTail(t, middle, []float64{3})
	assertTail(t, upper, []float64{3 + 2*math.Sqrt2})
	assertTail(t, lower, []float64{3 - 2*math.Sqrt2})
}

func TestShortSeriesIsAllWarmup(t *testing.T) {
	for _, got := range [][]float64{SMA([]float64{1}, 3), EMA([]float64{1}, 3), RSI([]float64{1, 2}, 3)} {
		for _, v := range got {
			if !math.IsNaN(v) {
				t.Fatalf("got %v", got)
			}
		}
	}
}
