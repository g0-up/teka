import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useTheme } from "@/components/shared/theme-context";
import { ThemeProvider } from "@/components/shared/theme-provider";

function ThemeProbe() {
  const { theme, resolvedTheme, setTheme } = useTheme();
  return (
    <button type="button" onClick={() => setTheme("dark")}>
      {theme}/{resolvedTheme}
    </button>
  );
}

describe("ThemeProvider", () => {
  beforeEach(() => {
    vi.stubGlobal(
      "matchMedia",
      vi.fn((query: string) => ({
        matches: query.includes("dark"),
        media: query,
        onchange: null,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
        addListener: vi.fn(),
        removeListener: vi.fn(),
        dispatchEvent: vi.fn(),
      })),
    );
    localStorage.setItem("teka-theme", "dark");
    document.documentElement.classList.add("dark");
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    localStorage.clear();
    document.documentElement.classList.remove("dark", "light");
  });

  it("stays light on a dark OS with a stored dark preference", () => {
    render(
      <ThemeProvider>
        <ThemeProbe />
      </ThemeProvider>,
    );

    expect(document.documentElement).not.toHaveClass("dark");
    expect(localStorage.getItem("teka-theme")).toBeNull();
    expect(screen.getByRole("button")).toHaveTextContent("light/light");
  });

  it("ignores requests to switch theme", () => {
    render(
      <ThemeProvider>
        <ThemeProbe />
      </ThemeProvider>,
    );

    screen.getByRole("button").click();

    expect(document.documentElement).not.toHaveClass("dark");
    expect(screen.getByRole("button")).toHaveTextContent("light/light");
  });

  it("does not crash when storage is blocked", () => {
    vi.spyOn(Storage.prototype, "removeItem").mockImplementation(() => {
      throw new Error("blocked");
    });

    render(
      <ThemeProvider>
        <ThemeProbe />
      </ThemeProvider>,
    );

    expect(document.documentElement).not.toHaveClass("dark");
  });
});
