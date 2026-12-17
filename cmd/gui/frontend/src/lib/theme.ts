import type { ThemeDTO } from "./types";

const vars: Record<string, string> = {
  background: "--bg",
  surface: "--surface",
  surfaceAlt: "--surface-alt",
  border: "--border",
  borderStrong: "--border-strong",
  text: "--text",
  dim: "--dim",
  faint: "--faint",
  accent: "--accent",
  info: "--info",
  green: "--green",
  amber: "--amber",
  red: "--red",
  checkBackground: "--check-bg",
  checkText: "--check-text",
  boardLight: "--board-light",
  boardDark: "--board-dark",
  lastMove: "--last-move",
  checkTint: "--check-tint",
  selectTint: "--select-tint",
  whiteFill: "--white-fill",
  whiteShade: "--white-shade",
  whiteOutline: "--white-outline",
  blackFill: "--black-fill",
  blackShade: "--black-shade",
  blackOutline: "--black-outline",
};

export function applyTheme(theme: ThemeDTO | undefined) {
  if (!theme) return;
  const root = document.documentElement;
  for (const [key, cssVar] of Object.entries(vars)) {
    const value = theme.colors[key];
    if (value) root.style.setProperty(cssVar, value);
  }
  root.dataset.theme = theme.id;
}

export function formatDate(iso: string): string {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleDateString(undefined, { day: "numeric", month: "short" });
}

export function formatClock(remainingMs: number): string {
  const totalSeconds = Math.max(0, Math.ceil(remainingMs / 1000));
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  return `${minutes}:${String(seconds).padStart(2, "0")}`;
}

export function formatInt(value: number): string {
  return value.toLocaleString("en-US");
}

export const PIECE_GLYPHS: Record<string, string> = {
  K: "♚",
  Q: "♛",
  R: "♜",
  B: "♝",
  N: "♞",
  P: "♟",
};

export function glyphFor(piece: string): string {
  return PIECE_GLYPHS[piece.toUpperCase()] ?? "";
}
