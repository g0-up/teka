import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { ContactDialog } from "../components/contact-dialog";
import { contactSingleChild, resetRosterStore, rosterHandlers } from "./roster-handlers";

beforeEach(() => {
  resetRosterStore();
  server.use(...rosterHandlers);
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("ContactDialog", () => {
  it("asks only for the contact's name and phone and sends exactly those", async () => {
    const user = userEvent.setup();
    let body: unknown;
    server.use(
      http.post(`${API_URL}/contacts`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(fail("CONFLICT", "phone already used"), { status: 409 });
      }),
    );
    const onSuccess = vi.fn();
    renderWithProviders(
      <ContactDialog open onOpenChange={() => undefined} onSuccess={onSuccess} />,
    );

    expect(await screen.findAllByRole("textbox")).toHaveLength(2);
    await user.type(screen.getByRole("textbox", { name: "Họ và tên" }), "Trần Văn Bình");
    await user.type(screen.getByRole("textbox", { name: "Số điện thoại" }), "0987654321");
    await user.click(screen.getByRole("button", { name: "Lưu" }));

    await vi.waitFor(() => expect(body).toBeDefined());
    expect(body).toEqual({ full_name: "Trần Văn Bình", phone: "0987654321" });
    // A duplicate phone lands on the phone field.
    expect(screen.getByRole("textbox", { name: "Số điện thoại" })).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(onSuccess).not.toHaveBeenCalled();
  });

  it("prefills an existing contact for editing", async () => {
    renderWithProviders(
      <ContactDialog open onOpenChange={() => undefined} contact={contactSingleChild} />,
    );

    expect(await screen.findByRole("textbox", { name: "Họ và tên" })).toHaveValue(
      contactSingleChild.full_name,
    );
    expect(screen.getByRole("textbox", { name: "Số điện thoại" })).toHaveValue(
      contactSingleChild.phone,
    );
  });
});
