import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { ContactsPage } from "../pages/contacts-page";
import {
  contactSingleChild,
  contactTwoChildren,
  getRosterStore,
  resetRosterStore,
  rosterHandlers,
} from "./roster-handlers";

/** A member-shaped `/centers/me` holding exactly `permissions`. */
function asMember(permissions: string[]) {
  server.use(
    http.get(`${API_URL}/centers/me`, () =>
      HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions })),
    ),
  );
}

/** Serves the month's balances and records each requested `year-month`. */
function mockBalances(outstandingByContact: Record<string, number>) {
  const months: string[] = [];
  server.use(
    http.get(`${API_URL}/collections/contact-balances`, ({ request }) => {
      const url = new URL(request.url);
      months.push(`${url.searchParams.get("year")}-${url.searchParams.get("month")}`);
      return HttpResponse.json(
        ok(
          Object.entries(outstandingByContact).map(([contact_id, outstanding]) => ({
            contact_id,
            outstanding,
          })),
        ),
      );
    }),
  );
  return months;
}

function renderContactsPage(route = "/contacts") {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<ContactsPage />, {
    route,
    path: "/contacts",
    extraRoutes: [{ path: "/students", element: <p>Trang học sinh</p> }],
  });
}

/** Pushes contacts "Phụ huynh 02" … up to `total` contacts in all. */
function seedContacts(total: number) {
  const store = getRosterStore();
  for (let index = store.contacts.length; index < total; index++) {
    store.contacts.push({
      ...contactSingleChild,
      id: `40000000-0000-4000-8000-${String(100 + index).padStart(12, "0")}`,
      full_name: `Phụ huynh ${String(index).padStart(2, "0")}`,
      phone: `+8490000${String(index).padStart(4, "0")}`,
    });
  }
}

/** Query strings of every `GET /contacts` list request made from now on. */
function captureContactListRequests() {
  const seen: URLSearchParams[] = [];
  server.events.on("request:start", ({ request }) => {
    const url = new URL(request.url);
    if (url.pathname.endsWith("/contacts")) {
      seen.push(url.searchParams);
    }
  });
  return seen;
}

function urlParams(router: { state: { location: { search: string } } }) {
  return new URLSearchParams(router.state.location.search);
}

function contactItemCount() {
  return within(screen.getByRole("list", { name: "Danh sách người liên hệ" })).getAllByRole(
    "listitem",
  ).length;
}

async function contactRow(name: string) {
  const list = await screen.findByRole("list", { name: "Danh sách người liên hệ" });
  return (await within(list).findByText(name)).closest("li")!;
}

beforeEach(() => {
  resetRosterStore();
  server.use(...rosterHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
  server.events.removeAllListeners("request:start");
});

describe("ContactsPage", () => {
  it("lists contacts without debt or write actions for contacts.view_all alone", async () => {
    asMember(["contacts.view_all"]);
    const months = mockBalances({ [contactTwoChildren.id]: 450_000 });
    renderContactsPage();

    const row = await contactRow(contactTwoChildren.full_name);
    expect(within(row).getByText("2 học sinh")).toBeInTheDocument();
    expect(within(row).getByRole("link")).toHaveAttribute(
      "href",
      `/contacts/${contactTwoChildren.id}`,
    );
    expect(within(row).queryByText(/Còn nợ/)).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Nợ phát sinh tháng")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Thêm người liên hệ" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Tự động ghép Zalo" })).not.toBeInTheDocument();
    // The balances endpoint needs billing.view_all, so it is never asked.
    expect(months).toEqual([]);
  });

  it("shows each family's outstanding for the month and refetches when the month changes", async () => {
    asMember(["contacts.view_all", "billing.view_all"]);
    const months = mockBalances({ [contactTwoChildren.id]: 450_000 });
    renderContactsPage("/contacts?month=2026-01");

    const owing = await contactRow(contactTwoChildren.full_name);
    expect(await within(owing).findByText("450.000 ₫")).toBeInTheDocument();
    // A family missing from the month's rows owes nothing.
    const settled = await contactRow(contactSingleChild.full_name);
    expect(within(settled).getByText("—")).toBeInTheDocument();
    expect(months).toEqual(["2026-1"]);

    const picker = screen.getByLabelText("Nợ phát sinh tháng");
    expect(picker).toHaveValue("2026-01");
    // jsdom's month input takes no typing; set the value as the picker does.
    fireEvent.change(picker, { target: { value: "2026-02" } });
    await waitFor(() => expect(months).toEqual(["2026-1", "2026-2"]));
  });

  it("keeps adding contacts for the owner only", async () => {
    renderContactsPage();

    expect(await screen.findByRole("button", { name: "Thêm người liên hệ" })).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Tự động ghép Zalo" })).toBeInTheDocument();
  });

  it("offers Zalo auto-matching to a member holding reports.send", async () => {
    asMember(["contacts.view_all", "reports.send"]);
    renderContactsPage();

    await contactRow(contactSingleChild.full_name);
    expect(await screen.findByRole("button", { name: "Tự động ghép Zalo" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Thêm người liên hệ" })).not.toBeInTheDocument();
  });

  it("searches contacts by phone through the page search", async () => {
    renderContactsPage();

    await contactRow(contactSingleChild.full_name);
    await userEvent.type(
      screen.getByRole("searchbox", { name: "Tìm theo tên hoặc số điện thoại" }),
      "987654",
    );
    const list = screen.getByRole("list", { name: "Danh sách người liên hệ" });
    await waitFor(() =>
      expect(within(list).queryByText(contactSingleChild.full_name)).not.toBeInTheDocument(),
    );
    expect(within(list).getByText(contactTwoChildren.full_name)).toBeInTheDocument();
  });
});

describe("ContactsPage access", () => {
  it("titles the page after its menu entry", async () => {
    renderContactsPage();

    expect(await screen.findByRole("heading", { level: 1, name: "Phụ huynh" })).toBeInTheDocument();
  });

  it("sends a member without contacts.view_all to the students, asking for no contact", async () => {
    asMember(["students.list"]);
    const seen = captureContactListRequests();
    renderContactsPage("/contacts?q=lan");

    expect(await screen.findByText("Trang học sinh")).toBeInTheDocument();
    expect(seen).toEqual([]);
  });
});

describe("ContactsPage paging", () => {
  it("pages the contacts 20 at a time without touching the debt month", async () => {
    seedContacts(25);
    const user = userEvent.setup();
    const seen = captureContactListRequests();
    const { router } = renderContactsPage("/contacts?month=2026-01");

    expect(await screen.findByText("Hiển thị 1–20 / 25")).toBeInTheDocument();
    expect(contactItemCount()).toBe(20);
    expect(seen.at(-1)!.get("per_page")).toBe("20");

    await user.click(screen.getByRole("button", { name: "Trang 2" }));

    expect(await screen.findByText("Hiển thị 21–25 / 25")).toBeInTheDocument();
    expect(contactItemCount()).toBe(5);
    expect(seen.at(-1)!.get("page")).toBe("2");
    expect(urlParams(router).get("page")).toBe("2");
    expect(urlParams(router).get("month")).toBe("2026-01");
  });

  it("returns to page 1 when the search changes", async () => {
    seedContacts(25);
    const user = userEvent.setup();
    const seen = captureContactListRequests();
    const { router } = renderContactsPage("/contacts?page=2");

    expect(await screen.findByText("Hiển thị 21–25 / 25")).toBeInTheDocument();
    await user.type(
      screen.getByRole("searchbox", { name: "Tìm theo tên hoặc số điện thoại" }),
      "phụ huynh",
    );

    expect(await screen.findByText("Hiển thị 1–20 / 23")).toBeInTheDocument();
    expect(urlParams(router).get("page")).toBeNull();
    expect(seen.at(-1)!.get("query")).toBe("phụ huynh");
    expect(seen.at(-1)!.get("page")).toBe("1");
  });
});

describe("ContactsPage load states", () => {
  it("shows a loading state while the contacts load", async () => {
    server.use(
      http.get(`${API_URL}/contacts`, async () => {
        await delay("infinite");
        return HttpResponse.json(ok([], listMeta(0)));
      }),
    );
    renderContactsPage();

    expect(await screen.findByText("Đang tải người liên hệ…")).toBeInTheDocument();
  });

  it("shows the empty state when no contact matches", async () => {
    server.use(http.get(`${API_URL}/contacts`, () => HttpResponse.json(ok([], listMeta(0)))));
    renderContactsPage();

    expect(await screen.findByText("Không tìm thấy người liên hệ.")).toBeInTheDocument();
  });

  it("shows a static error with a retry instead of claiming no contact matches", async () => {
    let requests = 0;
    server.use(
      http.get(`${API_URL}/contacts`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), {
          status: 500,
        });
      }),
    );
    const user = userEvent.setup();
    renderContactsPage();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được danh sách người liên hệ");
    expect(screen.queryByText("Không tìm thấy người liên hệ.")).not.toBeInTheDocument();

    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });
});
