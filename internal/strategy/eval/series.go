package eval

import "github.com/snehendu098/herdr/internal/strategy/spec"

func computeSeries(indicators map[string]spec.Indicator, candles []Candle) map[string][]float64 {
	series := priceSeries(candles)
	for name, ind := range indicators {
		lines := computeIndicator(ind, series)
		series[name] = lines[0]
		for j, line := range spec.IndicatorLines[ind.Type] {
			series[name+"."+line] = lines[j]
		}
	}
	return series
}

func priceSeries(candles []Candle) map[string][]float64 {
	fields := map[string]func(Candle) float64{
		"open":   func(c Candle) float64 { return c.Open },
		"high":   func(c Candle) float64 { return c.High },
		"low":    func(c Candle) float64 { return c.Low },
		"close":  func(c Candle) float64 { return c.Close },
		"volume": func(c Candle) float64 { return c.Volume },
	}
	series := make(map[string][]float64, len(fields))
	for name, field := range fields {
		values := make([]float64, len(candles))
		for i, c := range candles {
			values[i] = field(c)
		}
		series[name] = values
	}
	return series
}

func computeIndicator(ind spec.Indicator, prices map[string][]float64) [][]float64 {
	period := int(ind.Params["period"])
	closes := prices["close"]
	switch ind.Type {
	case "sma":
		return [][]float64{SMA(closes, period)}
	case "ema":
		return [][]float64{EMA(closes, period)}
	case "rsi":
		return [][]float64{RSI(closes, period)}
	case "atr":
		return [][]float64{ATR(prices["high"], prices["low"], closes, period)}
	case "macd":
		line, signal, hist := MACD(closes, int(ind.Params["fast"]), int(ind.Params["slow"]), int(ind.Params["signal"]))
		return [][]float64{line, signal, hist}
	}
	middle, upper, lower := Bollinger(closes, period, ind.Params["k"])
	return [][]float64{middle, upper, lower}
}
