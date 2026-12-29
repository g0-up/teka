import { expect, type Page } from "@playwright/test";

export interface Viewport {
  width: number;
  height: number;
}

export const VIEWPORTS = {
  desktop: { width: 1440, height: 900 },
  tablet: { width: 768, height: 1024 },
  phone: { width: 375, height: 812 },
  narrow: { width: 320, height: 720 },
} as const satisfies Record<string, Viewport>;

export type ViewportName = keyof typeof VIEWPORTS;

/** Viewports where the axe contrast/target-size scan runs (kept to two for run time). */
export const AXE_VIEWPORTS: readonly ViewportName[] = ["desktop", "phone"];

/**
 * Contrast and target size, plus the ARIA structure rules that catch a tab
 * outside a tablist, a radio outside a radiogroup, a listbox without options,
 * an IDREF to a missing element, and controls or links without a name.
 */
export const AXE_RULES = [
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

export interface UxRoute {
  /** Test and screenshot name. */
  name: string;
  /** Static path, or a resolver for routes whose id only the running app knows. */
  path: string | ((page: Page) => Promise<string>);
  auth: "owner" | "public";
  /** Also audit at 320×720 (routes that overflowed at reflow width in round 1). */
  narrow?: boolean;
  /** A tab of another audited page, so it shares that page's tab title. */
  tabOf?: string;
}

/**
 * Thrown by a path resolver when the seed has nothing to open (no student, no
 * template lesson…). The audit skips that route with this message instead of
 * failing on missing data or passing without checking anything.
 */
export class SeedDataMissing extends Error {
  constructor(message: string) {
    super(message);
    this.name = "SeedDataMissing";
  }
}

/** How long a resolver waits for the first row of a list before calling the seed empty. */
const FIRST_ROW_TIMEOUT_MS = 10_000;

/** `/billing` redirects to the current period; follow it instead of hardcoding an id. */
async function currentBillingPeriodId(page: Page): Promise<string> {
  await page.goto("/billing");
  await expect(page).toHaveURL(/\/billing\/[^/]+$/);
  const periodId = new URL(page.url()).pathname.split("/").pop();
  if (!periodId) throw new SeedDataMissing("no current billing period");
  return periodId;
}

async function currentBillingPath(page: Page): Promise<string> {
  return `/billing/${await currentBillingPeriodId(page)}`;
}

/**
 * Opens the first visible link matching `selector` on the current page, the way a
 * user picks the first row of a list, and returns the path it lands on.
 */
async function openFirstLink(
  page: Page,
  selector: string,
  target: RegExp,
  missing: string,
): Promise<string> {
  const link = page.locator(selector).filter({ visible: true }).first();
  try {
    await link.waitFor({ state: "visible", timeout: FIRST_ROW_TIMEOUT_MS });
  } catch {
    throw new SeedDataMissing(missing);
  }
  await link.click();
  await expect(page).toHaveURL(target);
  const url = new URL(page.url());
  return `${url.pathname}${url.search}`;
}

async function firstStudentPath(page: Page): Promise<string> {
  await page.goto("/students");
  return openFirstLink(
    page,
    'a[href^="/students/"]:not([href^="/students/import"])',
    /\/students\/[^/?]+$/,
    "no student in the list at /students",
  );
}

async function firstContactPath(page: Page): Promise<string> {
  await page.goto("/contacts");
  return openFirstLink(
    page,
    'a[href^="/contacts/"]',
    /\/contacts\/[^/?]+$/,
    "no contact in the list at /contacts",
  );
}

async function firstTemplateLessonPath(page: Page): Promise<string> {
  await page.goto("/library");
  await openFirstLink(
    page,
    'a[href^="/library/templates/"]:not([href="/library/templates/new"])',
    /\/library\/templates\/[^/?]+/,
    "no lesson template at /library",
  );
  return openFirstLink(
    page,
    'a[href*="/lessons/"]',
    /\/library\/templates\/[^/]+\/lessons\/[^/?]+$/,
    "the first lesson template has no lesson",
  );
}

/**
 * The first outstanding invoice, opened from "Thu tiền". The month review
 * ("Chốt sổ") links its invoices only while the month is open, and the billing
 * spec closes the current month earlier in a full run; the collections list
 * holds every issued invoice still owed (the seed's closed month included)
 * whatever state the current month is in.
 */
async function firstInvoicePath(page: Page): Promise<string> {
  await page.goto("/collections?view=all");
  return openFirstLink(
    page,
    'a[href^="/invoices/"]',
    /\/invoices\/[^/?]+$/,
    "no outstanding invoice to open at /collections",
  );
}

export const UX_ROUTES: readonly UxRoute[] = [
  { name: "home", path: "/", auth: "owner" },
  { name: "sessions", path: "/sessions", auth: "owner" },
  { name: "classbook", path: "/classbook", auth: "owner", narrow: true },
  { name: "contacts", path: "/contacts", auth: "owner" },
  { name: "classes", path: "/classes", auth: "owner", narrow: true },
  { name: "class-invitations", path: "/class-invitations", auth: "owner" },
  { name: "paths", path: "/paths", auth: "owner" },
  { name: "courses", path: "/courses", auth: "owner" },
  { name: "library", path: "/library", auth: "owner" },
  { name: "library-materials", path: "/library/materials", auth: "owner" },
  { name: "library-exercises", path: "/library/exercises", auth: "owner" },
  { name: "billing", path: currentBillingPath, auth: "owner" },
  { name: "invoice", path: firstInvoicePath, auth: "owner" },
  { name: "collections", path: "/collections", auth: "owner" },
  {
    name: "notifications",
    path: async (page) => `/notifications/${await currentBillingPeriodId(page)}`,
    auth: "owner",
    // The send step that "Gửi thông báo" opens, under the same tab title.
    tabOf: "reports",
  },
  { name: "template-lesson", path: firstTemplateLessonPath, auth: "owner" },
  { name: "lesson-plans", path: "/lesson-plans", auth: "owner", narrow: true },
  { name: "students", path: "/students", auth: "owner" },
  { name: "student-detail", path: firstStudentPath, auth: "owner" },
  { name: "contact-detail", path: firstContactPath, auth: "owner" },
  { name: "billing-catalog", path: "/billing-catalog", auth: "owner" },
  { name: "billing-settings", path: "/billing-settings", auth: "owner" },
  { name: "center", path: "/center", auth: "owner" },
  { name: "center-permissions", path: "/center/permissions", auth: "owner" },
  { name: "audit", path: "/audit", auth: "owner" },
  { name: "tasks", path: "/tasks", auth: "owner" },
  { name: "reports", path: "/reports", auth: "owner" },
  { name: "profile", path: "/profile", auth: "owner", narrow: true },
  { name: "login", path: "/login", auth: "public" },
  { name: "forgot-password", path: "/forgot-password", auth: "public" },
  { name: "not-found", path: "/khong-ton-tai", auth: "public" },
];

/** Viewports a route is audited at. */
export function viewportsFor(route: UxRoute): ViewportName[] {
  const base: ViewportName[] = ["desktop", "tablet", "phone"];
  return route.narrow ? [...base, "narrow"] : base;
}
