import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { createMemoryRouter, Outlet, RouterProvider } from "react-router";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { RouteDocumentTitle } from "@/components/shared/document-title";
import { useAuthStore } from "@/features/auth";
import { server } from "@/test/msw/server";
import { signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { collectionsRoutes } from "../routes";
import { collectionsHandlers, fixturePeriod, resetCollectionsStore } from "./collections-handlers";

function renderApp(path: string) {
  signInAs(testPrimaryTeacher);
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  const router = createMemoryRouter(
    [
      {
        element: (
          <>
            <RouteDocumentTitle />
            <Outlet />
          </>
        ),
        children: collectionsRoutes,
      },
    ],
    { initialEntries: [path] },
  );
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return router;
}

beforeEach(() => {
  mockViewport(1024);
  resetCollectionsStore();
  server.use(...collectionsHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
  document.title = "";
});

describe("collections routes", () => {
  it("serves Thu tiền at /collections with no period id", async () => {
    renderApp("/collections");

    expect(
      await screen.findByRole("radiogroup", { name: "Cách xem" }, { timeout: 5000 }),
    ).toBeInTheDocument();
    await waitFor(() => expect(document.title).toBe("Thu tiền · Teka"));
  });

  it("sends the old per-month address into the page's period mode", async () => {
    const router = renderApp(`/collections/${fixturePeriod.id}?view=class&status=unpaid`);

    await waitFor(() => expect(router.state.location.pathname).toBe("/collections"));
    const search = new URLSearchParams(router.state.location.search);
    expect(search.get("view")).toBe("all");
    expect(search.get("period_id")).toBe(fixturePeriod.id);
    expect(search.get("group")).toBe("class");
    expect(search.get("status")).toBe("unpaid");
    await waitFor(() => expect(document.title).toBe("Thu tiền · Teka"));
  });
});
