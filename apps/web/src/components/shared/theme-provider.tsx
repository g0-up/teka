import { useEffect, type ReactNode } from "react";

import { ThemeContext, type ThemeContextValue } from "@/components/shared/theme-context";

/** Key an older build used to store a dark/light/system preference. */
const LEGACY_STORAGE_KEY = "teka-theme";

const LIGHT_THEME: ThemeContextValue = {
  theme: "light",
  resolvedTheme: "light",
  setTheme: () => undefined,
};

/**
 * Pins the light theme. A `dark` class on <html> would switch shadcn's `dark:`
 * variants and tokens on while the hv kit stays light, so it is removed along
 * with the stale preference an older build saved.
 */
export function ThemeProvider({ children }: { children: ReactNode }) {
  useEffect(() => {
    const root = document.documentElement;
    root.classList.remove("dark");
    root.classList.add("light");
    // localStorage can throw (privacy modes, blocked storage); this provider
    // sits above the ErrorBoundary, so a cleanup failure must not crash.
    try {
      localStorage.removeItem(LEGACY_STORAGE_KEY);
    } catch {
      // Nothing to clean up.
    }
  }, []);

  return <ThemeContext value={LIGHT_THEME}>{children}</ThemeContext>;
}
