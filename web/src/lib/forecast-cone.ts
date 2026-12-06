export interface ConePoint {
  time: number;
  value: number;
}

interface ConeInput {
  lastTs: string;
  last: string;
  p5: string;
  p50: string;
  p95: string;
  horizonHours: number;
  steps?: number;
}

const HOUR_S = 3600;

// Uncertainty grows with sqrt(time), so interpolate the band edges on a sqrt curve.
export function forecastCone({ lastTs, last, p5, p50, p95, horizonHours, steps = 12 }: ConeInput) {
  const start = Date.parse(lastTs) / 1000;
  const base = Number(last);
  const line = (end: string, curve: (f: number) => number) =>
    Array.from({ length: steps + 1 }, (_, i) => {
      const f = i / steps;
      return { time: start + Math.round(f * horizonHours * HOUR_S), value: base + (Number(end) - base) * curve(f) };
    });
  return { p5: line(p5, Math.sqrt), p50: line(p50, (f) => f), p95: line(p95, Math.sqrt) };
}
