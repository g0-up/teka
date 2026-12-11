/// <reference lib="dom" />
import { AxeBuilder } from "@axe-core/playwright";
import { expect, test as base, type BrowserContext, type Page } from "@playwright/test";

import { loginAsOwner } from "./helpers/auth.js";
import {
  AXE_VIEWPORTS,
  SeedDataMissing,
  UX_ROUTES,
  VIEWPORTS,
  viewportsFor,
  type UxRoute,
  type ViewportName,
} from "./helpers/ux-routes.js";

/**
 * UX guard for the web app's DONE contract: no horizontal page overflow,
 * exactly one h1, a per-route tab title, and no violations of the axe rules in
 * `AXE_RULES` (contrast, target size, ARIA structure, accessible names). Layout-dependent checks (overflow from absolutely
 * positioned descendants escaping a scroll box) only reproduce in a real
 * browser, which is why this lives in e2e rather than jsdom.
 *
 * Signs in once per worker and opens every owner route in that same browser
 * context. Separate contexts restored from one saved session would each
 * rotate the same refresh token, and the API revokes the session on reuse.
 */

const SCREENSHOT_DIR = "test-results/ux-audit";

/**
 * Contrast and target size, plus the ARIA structure rules that catch a tab
 * outside a tablist, a radio outside a radiogroup, a listbox without options,
 * an IDREF to a missing element, and controls or links without a name.
 */
const AXE_RULES = [
  "color-contrast",
  "target-size",
  "aria-required-children",
  "aria-required-parent",
  "aria-valid-attr-value",
  "aria-allowed-attr",
  "aria-allowed-role",
  "button-name",
  "link-name",
  "label",
];

const test = base.extend<object, { ownerContext: BrowserContext }>({
  ownerContext: [
    async ({ browser }, use) => {
      const context = await browser.newContext();
      await loginAsOwner(await context.newPage());
      await use(context);
      await context.close();
    },
    { scope: "worker" },
  ],
});

async function resolvePath(page: Page, route: UxRoute): Promise<string> {
  return typeof route.path === "string" ? route.path : route.path(page);
}

/**
 * Opens `route`. Returns why it could not when the seed has nothing for the
 * route's resolver to open, so callers skip it by name instead of failing.
 */
async function openRoute(page: Page, route: UxRoute): Promise<string | null> {
  let path: string;
  try {
    path = await resolvePath(page, route);
  } catch (error) {
    if (error instanceof SeedDataMissing) return `${route.name}: ${error.message}`;
    throw error;
  }
  await page.goto(path);
  await page.waitForLoadState("networkidle");
  // Lazy route chunks and first queries settle before the checks read layout.
  await expect(page.locator("#root")).not.toBeEmpty();
  return null;
}

/** A page at `viewport`: in the shared signed-in context, or a fresh one for public routes. */
async function withRoutePage(
  ownerContext: BrowserContext,
  browserContext: () => Promise<BrowserContext>,
  route: UxRoute,
  viewport: ViewportName,
  run: (page: Page) => Promise<void>,
) {
  const context = route.auth === "owner" ? ownerContext : await browserContext();
  const page = await context.newPage();
  await page.setViewportSize(VIEWPORTS[viewport]);
  try {
    await run(page);
  } finally {
    await page.close();
    if (context !== ownerContext) await context.close();
  }
}

for (const route of UX_ROUTES) {
  for (const viewport of viewportsFor(route)) {
    const runAxe = AXE_VIEWPORTS.includes(viewport);
    const checks = ["overflow", "h1", "title", ...(runAxe ? ["axe"] : [])];

    test(`${route.name} @ ${viewport}: ${checks.join(", ")}`, async ({ browser, ownerContext }) => {
      await withRoutePage(
        ownerContext,
        () => browser.newContext(),
        route,
        viewport,
        async (page) => {
          const missing = await openRoute(page, route);
          test.skip(missing !== null, missing ?? "");
          await page.screenshot({
            path: `${SCREENSHOT_DIR}/${viewport}-${route.name}.png`,
            fullPage: true,
          });

          const overflow = await page.evaluate(
            () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
          );
          expect.soft(overflow, "horizontal page overflow (px)").toBe(0);

          await expect.soft(page.locator("h1"), "exactly one h1").toHaveCount(1);

          const title = await page.title();
          expect.soft(title, "route-specific tab title").not.toBe("Teka");
          expect.soft(title, "tab title format").toMatch(/ · Teka$/);

          if (runAxe) {
            const results = await new AxeBuilder({ page }).withRules(AXE_RULES).analyze();
            const summary = results.violations.map((violation) => ({
              rule: violation.id,
              targets: violation.nodes.map((node) => node.target.join(" ")).slice(0, 8),
            }));
            expect.soft(summary, `axe violations (${AXE_RULES.join(", ")})`).toEqual([]);
          }
        },
      );
    });
  }
}

test("every audited route has a distinct title", async ({ browser, ownerContext }) => {
  // Visits every audited route once; the default 30s budget is per page.
  test.setTimeout(UX_ROUTES.length * 15_000);
  const titles = new Map<string, string>();
  for (const route of UX_ROUTES.filter((r) => !r.tabOf)) {
    await withRoutePage(
      ownerContext,
      () => browser.newContext(),
      route,
      "desktop",
      async (page) => {
        const missing = await openRoute(page, route);
        if (missing !== null) {
          test.info().annotations.push({ type: "skipped route", description: missing });
          return;
        }
        titles.set(route.name, await page.title());
      },
    );
  }
  const byTitle = new Map<string, string[]>();
  for (const [name, title] of titles) {
    byTitle.set(title, [...(byTitle.get(title) ?? []), name]);
  }
  const duplicates = [...byTitle].filter(([, names]) => names.length > 1);
  expect(duplicates, "routes sharing a tab title").toEqual([]);
});

test.describe("wide tables on a phone", () => {
  test("a wide table scrolls inside its region instead of widening the page", async ({
    ownerContext,
  }) => {
    const page = await ownerContext.newPage();
    await page.setViewportSize(VIEWPORTS.phone);
    try {
      await page.goto("/classes");
      const region = page.getByRole("region", { name: "Bảng danh sách lớp" });
      await expect(region).toBeVisible();
      const scroll = await region.evaluate((el) => el.scrollWidth - el.clientWidth);
      expect(scroll, "table still scrolls inside its region").toBeGreaterThan(0);
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      );
      expect(overflow, "horizontal page overflow (px)").toBe(0);
    } finally {
      await page.close();
    }
  });

  test("an empty filter result stays on screen", async ({ ownerContext }) => {
    const page = await ownerContext.newPage();
    await page.setViewportSize(VIEWPORTS.phone);
    try {
      await page.goto("/courses");
      await page.getByRole("searchbox", { name: "Tìm khóa học" }).fill("zzz-khong-khop");
      await expect(page.getByText("Không có khóa nào khớp.")).toBeInViewport();
    } finally {
      await page.close();
    }
  });
});

/**
 * Distinct computed colors of the page root and every control, sorted. A
 * `dark:` variant or a UA control color that followed the OS scheme would
 * change one of them, which checking only the `dark` class would miss. A set
 * keeps the check stable when the two sessions render a different number of
 * controls, such as a toast that only one of them shows.
 */
async function controlColors(page: Page): Promise<string[]> {
  return page
    .evaluate(() =>
      [...document.querySelectorAll("html, body, input, textarea, select, button, a, label")].map(
        (element) => {
          const style = getComputedStyle(element);
          return [
            element.tagName,
            style.backgroundColor,
            style.color,
            style.borderTopColor,
            style.colorScheme,
          ].join(" ");
        },
      ),
    )
    .then((colors) => [...new Set(colors)].sort());
}

/**
 * Loaded CSS that follows the OS scheme. Tailwind's `dark:` falls back to
 * `prefers-color-scheme: dark` without the class-based `@custom-variant`, and
 * the generated ui components use it only on hover, focus and checked states,
 * which a resting-color comparison never sees.
 */
async function osDarkStyleRules(page: Page): Promise<number> {
  return page.evaluate(
    () =>
      [...document.styleSheets]
        .flatMap((sheet) => {
          try {
            return [...sheet.cssRules].map((rule) => rule.cssText);
          } catch {
            return []; // cross-origin sheet: not ours, unreadable
          }
        })
        .join("\n")
        .match(/prefers-color-scheme:\s*dark/g)?.length ?? 0,
  );
}

test.describe("an OS set to dark mode", () => {
  const darkRoutes = [
    { name: "login", path: "/login", auth: "public" },
    { name: "home", path: "/", auth: "owner" },
  ] as const;

  for (const route of darkRoutes) {
    test(`${route.name} keeps the light theme`, async ({ browser, ownerContext }) => {
      const lightContext =
        route.auth === "owner" ? ownerContext : await browser.newContext({ colorScheme: "light" });
      const darkContext = await browser.newContext({ colorScheme: "dark" });
      try {
        const light = await lightContext.newPage();
        await light.setViewportSize(VIEWPORTS.desktop);
        await light.goto(route.path);
        await light.waitForLoadState("networkidle");
        const lightColors = await controlColors(light);
        await light.close();

        const dark = await darkContext.newPage();
        await dark.setViewportSize(VIEWPORTS.desktop);
        if (route.auth === "owner") await loginAsOwner(dark);
        await dark.goto(route.path);
        await dark.waitForLoadState("networkidle");

        expect(
          await dark.evaluate(() => document.documentElement.classList.contains("dark")),
          "dark class on <html>",
        ).toBe(false);
        expect(await controlColors(dark), "computed control colors").toEqual(lightColors);
        expect(await osDarkStyleRules(dark), "CSS rules keyed on prefers-color-scheme: dark").toBe(
          0,
        );

        const results = await new AxeBuilder({ page: dark })
          .withRules(["color-contrast"])
          .analyze();
        expect(results.violations.map((violation) => violation.id)).toEqual([]);
      } finally {
        await darkContext.close();
        if (lightContext !== ownerContext) await lightContext.close();
      }
    });
  }
});
