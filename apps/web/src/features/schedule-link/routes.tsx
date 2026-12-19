import type { RouteObject } from "react-router";

import type { RouteHandle } from "@/components/shared/document-title";

/**
 * Public route. The app router mounts it directly under the root layout —
 * not the auth layout, which redirects signed-in users away, and not the
 * protected shell, which would send a family to the login page.
 */
export const scheduleLinkRoutes: RouteObject[] = [
  {
    path: "/lich/:token",
    handle: { title: "Lịch học" } satisfies RouteHandle,
    lazy: async () => ({
      Component: (await import("./pages/public-schedule-page")).PublicSchedulePage,
    }),
  },
];
