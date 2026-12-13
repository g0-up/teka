import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { CollectionsPage } from "../pages/collections-page";
import {
  classMath,
  collectionsHandlers,
  contactSingleChildOwing,
  contactTwoChildren,
  contactUnderpaid,
  fixturePeriod,
  resetCollectionsStore,
} from "./collections-handlers";

function renderCollectionsPage(route = `/collections/${fixturePeriod.id}`) {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<CollectionsPage />, { route, path: "/collections/:periodId" });
}

beforeEach(() => {
  resetCollectionsStore();
  server.use(...collectionsHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("CollectionsPage", () => {
  it("defaults to the by-contact view without a ?view= param", async () => {
    renderCollectionsPage();

    expect(await screen.findByText(contactTwoChildren.full_name)).toBeInTheDocument();
    const viewSwitch = screen.getByRole("radiogroup", { name: "Chế độ xem" });
    expect(within(viewSwitch).getByRole("radio", { name: "Theo phụ huynh" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
  });

  it("picks a class from the class picker in the by-class view", async () => {
    const user = userEvent.setup();
    const { router } = renderCollectionsPage(`/collections/${fixturePeriod.id}?view=class`);

    expect(await screen.findByText("Chọn một lớp để xem.")).toBeInTheDocument();
    expect(
      within(screen.getByRole("radiogroup", { name: "Chế độ xem" })).getByRole("radio", {
        name: "Theo lớp",
      }),
    ).toHaveAttribute("aria-checked", "true");
    await screen.findByRole("combobox", { name: "Lớp Chọn lớp" });

    await pickOption(user, screen, "Lớp Chọn lớp", classMath.name);

    expect(await screen.findByRole("combobox", { name: `Lớp ${classMath.name}` })).toHaveAttribute(
      "data-value",
      classMath.id,
    );
    expect(new URLSearchParams(router.state.location.search).get("class_id")).toBe(classMath.id);
  });

  it("reaches a class past the picker's first 20 by typing its name", async () => {
    const user = userEvent.setup();
    const many = Array.from({ length: 25 }, (_, index) => ({
      ...classMath,
      id: `94000000-0000-4000-8000-${String(index + 1).padStart(12, "0")}`,
      name: `Lớp ${String(index + 1).padStart(2, "0")}`,
    }));
    const queries: (string | null)[] = [];
    server.use(
      http.get(`${API_URL}/classes`, ({ request }) => {
        const q = new URL(request.url).searchParams.get("q");
        queries.push(q);
        const matches = many.filter((klass) => !q || klass.name.includes(q));
        return HttpResponse.json(ok(matches.slice(0, 20), listMeta(matches.length)));
      }),
    );
    const { router } = renderCollectionsPage(`/collections/${fixturePeriod.id}?view=class`);

    await user.click(await screen.findByRole("combobox", { name: "Lớp Chọn lớp" }));
    expect(screen.getByText("Hiển thị 20 / 25 — gõ để thu hẹp")).toBeInTheDocument();
    await user.type(screen.getByRole("searchbox", { name: "Tìm lớp" }), "Lớp 24");
    await waitFor(() => expect(queries).toContain("Lớp 24"));
    await user.click(await screen.findByRole("option", { name: "Lớp 24" }));
    expect(new URLSearchParams(router.state.location.search).get("class_id")).toBe(many[23]!.id);
  });

  it("reaches the unpaid filter in one interaction and reduces the row set", async () => {
    const user = userEvent.setup();
    renderCollectionsPage();

    await screen.findByText(contactTwoChildren.full_name);
    expect(screen.getByText(contactSingleChildOwing.full_name)).toBeInTheDocument();
    expect(screen.getByText(contactUnderpaid.full_name)).toBeInTheDocument();

    const statusFilter = screen.getByRole("radiogroup", { name: "Lọc theo trạng thái" });
    expect(within(statusFilter).getByRole("radio", { name: "Tất cả" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    const unpaid = within(statusFilter).getByRole("radio", { name: "Chưa đóng" });
    await user.click(unpaid);
    expect(unpaid).toHaveAttribute("aria-checked", "true");

    expect(await screen.findByText(contactSingleChildOwing.full_name)).toBeInTheDocument();
    expect(screen.queryByText(contactTwoChildren.full_name)).not.toBeInTheDocument();
    expect(screen.queryByText(contactUnderpaid.full_name)).not.toBeInTheDocument();
  });

  it("keeps Thu tiền but hides Nhắc nợ from a plain member (D8)", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh" })),
      ),
    );
    renderCollectionsPage();

    await screen.findByText(contactTwoChildren.full_name);
    // Payments stay member work; creating reminder sends does not.
    expect(screen.getAllByRole("button", { name: "Thu tiền" }).length).toBeGreaterThan(0);
    expect(screen.queryByRole("button", { name: "Nhắc nợ" })).not.toBeInTheDocument();
  });

  it("offers Nhắc nợ to the owner by default", async () => {
    renderCollectionsPage();

    // findAll: the button appears only once /centers/me resolves owner-shaped.
    expect((await screen.findAllByRole("button", { name: "Nhắc nợ" })).length).toBeGreaterThan(0);
  });
});

describe("CollectionsPage load states", () => {
  const collectionsUrl = `${API_URL}/billing-periods/:id/collections`;

  it("shows a loading state while the contact rows load", async () => {
    server.use(
      http.get(collectionsUrl, async () => {
        await delay("infinite");
        return HttpResponse.json(ok([], listMeta(0)));
      }),
    );
    renderCollectionsPage();

    expect(await screen.findByText("Đang tải công nợ phụ huynh…")).toBeInTheDocument();
  });

  it("shows the empty state when the period has no contact rows", async () => {
    server.use(http.get(collectionsUrl, () => HttpResponse.json(ok([], listMeta(0)))));
    renderCollectionsPage();

    expect(await screen.findByText("Không có phụ huynh nào.")).toBeInTheDocument();
  });

  it("shows a static error with a retry that refetches the contact rows", async () => {
    let requests = 0;
    server.use(
      http.get(collectionsUrl, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), {
          status: 500,
        });
      }),
    );
    const user = userEvent.setup();
    renderCollectionsPage();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được công nợ phụ huynh");
    expect(screen.queryByText(/internal server error/i)).not.toBeInTheDocument();

    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });
});
