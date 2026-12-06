// Canvas charts can't read CSS variables; keep in sync with globals.css.
export const PALETTE = {
  bg: "#171717",
  grid: "#262626",
  border: "#2e2e2e",
  text: "#a1a1a1",
  bone: "#fafafa",
  brass: "#e2a9f1",
  bull: "#10b981",
  bear: "#ff6467",
  sky: "#818cf8",
} as const;

export const SERIES_COLORS = [PALETTE.brass, "#6366f1", PALETTE.bull, "#f59e0b", PALETTE.bear, "#a1a1a1"];
