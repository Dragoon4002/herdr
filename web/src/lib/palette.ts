// Canvas charts can't read CSS variables; keep in sync with globals.css.
export const PALETTE = {
  bg: "#1a1a1a",
  grid: "#262626",
  border: "#2e2e2e",
  text: "#a1a1a1",
  bone: "#fafafa",
  brass: "#e2a9f1",
  bull: "#4fc7c4",
  bear: "#d9534f",
  sky: "#d4b26a",
} as const;

export const SERIES_COLORS = [PALETTE.brass, "#8a8a8a", PALETTE.bull, "#d4b26a", PALETTE.bear, "#a1a1a1"];
