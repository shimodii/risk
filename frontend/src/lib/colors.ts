import type { ColorId } from "../types";

export interface PlayerPalette {
  base: string;
  light: string;
  dark: string;
  label: string;
}

export const PLAYER_COLORS: Record<ColorId, PlayerPalette> = {
  crimson: { base: "#d9434b", light: "#f07a80", dark: "#7a1d22", label: "Crimson" },
  cobalt: { base: "#3d7be0", light: "#7aa8f5", dark: "#1a3a72", label: "Cobalt" },
  jade: { base: "#2fae6a", light: "#6bd59b", dark: "#135a35", label: "Jade" },
  amber: { base: "#e3a23a", light: "#f5c97a", dark: "#7a5212", label: "Amber" },
  violet: { base: "#9466e6", light: "#bb9bf5", dark: "#4a2a85", label: "Violet" },
  rose: { base: "#e0629f", light: "#f39ac4", dark: "#7c2251", label: "Rose" },
};

export const COLOR_IDS = Object.keys(PLAYER_COLORS) as ColorId[];

export function palette(color: string | undefined): PlayerPalette {
  return PLAYER_COLORS[(color ?? "") as ColorId] ?? { base: "#6b7280", light: "#9ca3af", dark: "#374151", label: "Neutral" };
}
