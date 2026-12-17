import type { RouteObject } from "react-router";

import type { RouteHandle } from "@/components/shared/document-title";

import { PeriodRedirect } from "./components/period-redirect";

/**
 * Mounted by the app router inside the protected dashboard layout. Pages
 * load through route.lazy so each lands in its own build chunk, following
 * `apps/web/src/features/dashboard/routes.tsx`. "Thu tiền" is one
 * center-wide page (`collections`); the old per-month path redirects into
 * its period mode. "Gửi thông báo" (`notifications/:periodId`) stays a
 * sibling top-level path.
 */
export const collectionsRoutes: RouteObject[] = [
  {
    path: "collections",
    handle: { title: "Thu tiền" } satisfies RouteHandle,
    lazy: async () => ({
      Component: (await import("./pages/collections-center-page")).CollectionsCenterPage,
    }),
  },
  {
    path: "collections/:periodId",
    handle: { title: "Thu tiền" } satisfies RouteHandle,
    Component: PeriodRedirect,
  },
  {
    path: "notifications/:periodId",
    handle: { title: "Gửi thông báo" } satisfies RouteHandle,
    lazy: async () => ({
      Component: (await import("./pages/notifications-page")).NotificationsPage,
    }),
  },
];
