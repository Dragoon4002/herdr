package eval

import "math"

const (
	RSI_MAX     = 100
	RSI_NEUTRAL = 50
)

func nanSeries(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}

func SMA(x []float64, n int) []float64 {
	out := nanSeries(len(x))
	sum := 0.0
	for i, v := range x {
		sum += v
		if i >= n {
			sum -= x[i-n]
		}
		if i >= n-1 {
			out[i] = sum / float64(n)
		}
	}
	return out
}

// Seeded with the SMA of the first n values (StockCharts/TA-Lib convention); leading NaNs are skipped.
func EMA(x []float64, n int) []float64 {
	out := nanSeries(len(x))
	start := firstValid(x)
	if start < 0 || len(x)-start < n {
		return out
	}
	alpha := 2 / float64(n+1)
	out[start+n-1] = SMA(x[start:start+n], n)[n-1]
	for i := start + n; i < len(x); i++ {
		out[i] = alpha*x[i] + (1-alpha)*out[i-1]
	}
	return out
}

func firstValid(x []float64) int {
	for i, v := range x {
		if !math.IsNaN(v) {
			return i
		}
	}
	return -1
}

// Wilder smoothing: simple mean of the first n values, then avg = (prev*(n-1) + v) / n.
func wilder(x []float64, n, start int) []float64 {
	out := nanSeries(len(x))
	if len(x)-start < n {
		return out
	}
	sum := 0.0
	for _, v := range x[start : start+n] {
		sum += v
	}
	out[start+n-1] = sum / float64(n)
	for i := start + n; i < len(x); i++ {
		out[i] = (out[i-1]*float64(n-1) + x[i]) / float64(n)
	}
	return out
}

func RSI(closes []float64, n int) []float64 {
	gains, losses := make([]float64, len(closes)), make([]float64, len(closes))
	for i := 1; i < len(closes); i++ {
		change := closes[i] - closes[i-1]
		gains[i], losses[i] = math.Max(change, 0), math.Max(-change, 0)
	}
	avgGain, avgLoss := wilder(gains, n, 1), wilder(losses, n, 1)
	out := nanSeries(len(closes))
	for i := range closes {
		if math.IsNaN(avgGain[i]) {
			continue
		}
		out[i] = rsiValue(avgGain[i], avgLoss[i])
	}
	return out
}

// A flat window has no gains and no losses: neutral, not overbought.
func rsiValue(avgGain, avgLoss float64) float64 {
	switch {
	case avgLoss > 0:
		return RSI_MAX - RSI_MAX/(1+avgGain/avgLoss)
	case avgGain > 0:
		return RSI_MAX
	}
	return RSI_NEUTRAL
}

func ATR(high, low, closes []float64, n int) []float64 {
	trueRange := make([]float64, len(closes))
	for i := range closes {
		trueRange[i] = high[i] - low[i]
		if i > 0 {
			trueRange[i] = math.Max(trueRange[i], math.Max(math.Abs(high[i]-closes[i-1]), math.Abs(low[i]-closes[i-1])))
		}
	}
	return wilder(trueRange, n, 0)
}

func MACD(x []float64, fast, slow, signalPeriod int) (line, signal, hist []float64) {
	fastEMA, slowEMA := EMA(x, fast), EMA(x, slow)
	line = make([]float64, len(x))
	for i := range x {
		line[i] = fastEMA[i] - slowEMA[i]
	}
	signal = EMA(line, signalPeriod)
	hist = make([]float64, len(x))
	for i := range x {
		hist[i] = line[i] - signal[i]
	}
	return line, signal, hist
}

// Population standard deviation, matching Bollinger's original definition.
func Bollinger(x []float64, n int, k float64) (middle, upper, lower []float64) {
	middle, upper, lower = SMA(x, n), nanSeries(len(x)), nanSeries(len(x))
	for i := n - 1; i < len(x); i++ {
		variance := 0.0
		for _, v := range x[i-n+1 : i+1] {
			variance += (v - middle[i]) * (v - middle[i])
		}
		band := k * math.Sqrt(variance/float64(n))
		upper[i], lower[i] = middle[i]+band, middle[i]-band
	}
	return middle, upper, lower
}
