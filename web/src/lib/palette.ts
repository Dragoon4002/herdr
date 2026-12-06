// Canvas charts can't read CSS variables; keep in sync with globals.css.
export const PALETTE = {
  bg: "#0f2327",
  grid: "#1a3b42",
  border: "#2a4c53",
  text: "#9cb2ad",
  bone: "#ece7da",
  brass: "#e3b14e",
  bull: "#4fd1a0",
  bear: "#f2707c",
  sky: "#82b9ee",
} as const;

export const SERIES_COLORS = [PALETTE.brass, PALETTE.bull, PALETTE.sky, PALETTE.bear, "#b39ddb", "#9cb2ad"];
