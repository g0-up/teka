import { createContext, use } from "react";

export type Theme = "dark" | "light" | "system";

/**
 * The app ships one light theme; the hv kit has no dark palette. The context
 * keeps its shape so consumers (the toaster, test utils) need not change, but
 * the theme is always "light" and `setTheme` is a no-op.
 */
export interface ThemeContextValue {
  theme: "light";
  resolvedTheme: "light";
  setTheme: (theme: Theme) => void;
}

export const ThemeContext = createContext<ThemeContextValue | null>(null);

export function useTheme(): ThemeContextValue {
  const ctx = use(ThemeContext);
  if (!ctx) {
    throw new Error("useTheme must be used within ThemeProvider");
  }
  return ctx;
}
