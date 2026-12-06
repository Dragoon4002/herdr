"use client";

import {
  CandlestickSeries,
  ColorType,
  createChart,
  LineSeries,
  LineStyle,
  type IChartApi,
  type ISeriesApi,
  type UTCTimestamp,
} from "lightweight-charts";
import { useEffect, useRef } from "react";
import type { Candle, Forecast } from "@/lib/api/types";
import { forecastCone, type ConePoint } from "@/lib/forecast-cone";
import { PALETTE } from "@/lib/palette";

const HORIZON_HOURS = 24;
// Five days of hourly bars keeps the 24h cone readable instead of a sliver at the edge of a month.
const VISIBLE_BARS = 120;
const RIGHT_PAD_BARS = 3;
const CHART_HEIGHT = 380;

const toTime = (iso: string) => (Date.parse(iso) / 1000) as UTCTimestamp;
const asSeries = (points: ConePoint[]) => points.map((p) => ({ time: p.time as UTCTimestamp, value: p.value }));

// Sub-dollar assets like HBAR need more decimals, or every axis label rounds to the same "0.05".
function priceFormat(px: number) {
  const precision = px < 1 ? 5 : px < 100 ? 3 : 2;
  return { type: "price" as const, precision, minMove: 10 ** -precision };
}

function focus(c: IChartApi | null, bars: number, ahead: number) {
  c?.timeScale().setVisibleLogicalRange({ from: Math.max(0, bars - VISIBLE_BARS), to: bars + ahead + RIGHT_PAD_BARS });
}

interface PriceChartProps {
  candles: Candle[];
  forecast?: Forecast;
  livePx?: string;
  label: string;
}

export default function PriceChart({ candles, forecast, livePx, label }: PriceChartProps) {
  const el = useRef<HTMLDivElement>(null);
  const chart = useRef<IChartApi | null>(null);
  const candleSeries = useRef<ISeriesApi<"Candlestick"> | null>(null);
  const coneSeries = useRef<ISeriesApi<"Line">[]>([]);

  useEffect(() => {
    if (!el.current) return;
    const c = createChart(el.current, {
      height: CHART_HEIGHT,
      autoSize: true,
      layout: { background: { type: ColorType.Solid, color: "transparent" }, textColor: PALETTE.text, fontFamily: "Inter, ui-sans-serif, system-ui", attributionLogo: false },
      grid: { vertLines: { color: PALETTE.grid }, horzLines: { color: PALETTE.grid } },
      rightPriceScale: { borderColor: PALETTE.border },
      timeScale: { borderColor: PALETTE.border, timeVisible: true, rightOffset: 4 },
      crosshair: { vertLine: { labelBackgroundColor: PALETTE.border }, horzLine: { labelBackgroundColor: PALETTE.border } },
    });
    candleSeries.current = c.addSeries(CandlestickSeries, {
      upColor: PALETTE.bull,
      downColor: PALETTE.bear,
      borderVisible: false,
      wickUpColor: PALETTE.bull,
      wickDownColor: PALETTE.bear,
    });
    const band = { color: PALETTE.brass, lineWidth: 1 as const, lineStyle: LineStyle.Dashed, priceLineVisible: false, lastValueVisible: true, crosshairMarkerVisible: false };
    coneSeries.current = [c.addSeries(LineSeries, band), c.addSeries(LineSeries, { ...band, lineStyle: LineStyle.Solid, lineWidth: 2 }), c.addSeries(LineSeries, band)];
    chart.current = c;
    return () => {
      c.remove();
      chart.current = null;
    };
  }, []);

  useEffect(() => {
    candleSeries.current?.setData(candles.map((k) => ({ time: toTime(k.ts), open: +k.o, high: +k.h, low: +k.l, close: +k.c })));
    const fmt = priceFormat(Number(candles.at(-1)?.c ?? 1));
    [candleSeries.current, ...coneSeries.current].forEach((s) => s?.applyOptions({ priceFormat: fmt }));
    focus(chart.current, candles.length, 0);
  }, [candles]);

  useEffect(() => {
    const last = candles.at(-1);
    if (!forecast || !last) {
      coneSeries.current.forEach((s) => s.setData([]));
      return;
    }
    const cone = forecastCone({ lastTs: last.ts, last: last.c, p5: forecast.end_p5, p50: forecast.end_p50, p95: forecast.end_p95, horizonHours: HORIZON_HOURS, steps: HORIZON_HOURS });
    [cone.p5, cone.p50, cone.p95].forEach((line, i) => coneSeries.current[i]?.setData(asSeries(line)));
    focus(chart.current, candles.length, HORIZON_HOURS);
  }, [forecast, candles]);

  useEffect(() => {
    const last = candles.at(-1);
    if (!livePx || !last) return;
    const px = Number(livePx);
    candleSeries.current?.update({ time: toTime(last.ts), open: +last.o, high: Math.max(+last.h, px), low: Math.min(+last.l, px), close: px });
  }, [livePx, candles]);

  return <div ref={el} role="img" aria-label={label} style={{ height: CHART_HEIGHT }} />;
}
