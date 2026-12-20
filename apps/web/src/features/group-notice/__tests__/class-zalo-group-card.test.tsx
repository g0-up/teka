import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { API_URL, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { ClassZaloGroupCard } from "../components/class-zalo-group-card";
import { CLASS_ID, makeCandidate, mockClassGroup } from "./group-notice-handlers";

function zaloLinked(status: "linked" | "expired" = "linked") {
  server.use(
    http.get(`${API_URL}/me/zalo`, () =>
      HttpResponse.json(ok({ linked: true, display_name: "Cô Lan", status })),
    ),
  );
}

function renderCard(isOwner: boolean) {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<ClassZaloGroupCard classId={CLASS_ID} isOwner={isOwner} />);
}

const BOUND = {
  group_name: "Phụ huynh lớp Toán 5A",
  picked_at: "2026-12-19T03:00:00Z",
};

describe("ClassZaloGroupCard", () => {
  it("shows staff the group name and no actions", async () => {
    mockClassGroup(BOUND);
    renderCard(false);

    const card = await screen.findByRole("region", { name: "Nhóm Zalo của lớp" });
    expect(await within(card).findByText("Phụ huynh lớp Toán 5A")).toBeInTheDocument();
    expect(within(card).queryByRole("button")).not.toBeInTheDocument();
  });

  it("tells staff when the class has no group", async () => {
    mockClassGroup({ group_name: null, picked_at: null });
    renderCard(false);

    expect(await screen.findByText("Chưa gắn nhóm Zalo")).toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("offers the owner to change or unbind a bound group", async () => {
    zaloLinked();
    const api = mockClassGroup({ ...BOUND, group_id: "g-1", state: "ok" });
    const user = userEvent.setup();
    renderCard(true);

    expect(await screen.findByRole("button", { name: "Đổi nhóm" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Bỏ gắn" }));
    const confirm = await screen.findByRole("dialog", { name: "Bỏ gắn nhóm Zalo?" });
    await user.click(within(confirm).getByRole("button", { name: "Bỏ gắn" }));

    expect(await screen.findByText("Chưa gắn nhóm Zalo")).toBeInTheDocument();
    expect(api.calls.delete).toBe(1);
    expect(await screen.findByRole("button", { name: "Chọn nhóm" })).toBeInTheDocument();
  });

  it("binds a group picked in the dialog", async () => {
    zaloLinked();
    const api = mockClassGroup({ group_name: null, picked_at: null, state: "ok" }, [
      makeCandidate(),
    ]);
    const user = userEvent.setup();
    renderCard(true);

    await user.click(await screen.findByRole("button", { name: "Chọn nhóm" }));
    await user.click(
      await screen.findByRole("button", { name: "Chọn nhóm Phụ huynh lớp Toán 5A" }),
    );

    expect(await screen.findByText("Đã gắn nhóm Phụ huynh lớp Toán 5A")).toBeInTheDocument();
    expect(api.putBodies).toEqual([{ group_id: "g-1" }]);
    expect(await screen.findByRole("button", { name: "Đổi nhóm" })).toBeInTheDocument();
  });

  it("warns the owner that sending is blocked after the Zalo account changed", async () => {
    zaloLinked();
    mockClassGroup({ ...BOUND, group_id: "g-1", state: "account_changed" });
    renderCard(true);

    expect(await screen.findByText("Tài khoản Zalo đã đổi")).toBeInTheDocument();
    expect(screen.getByText(/Không gửi được thông báo vào nhóm/)).toBeInTheDocument();
  });

  it("links an owner without Zalo to the profile instead of the picker", async () => {
    mockClassGroup({ group_name: null, picked_at: null, state: "not_linked" });
    renderCard(true);

    expect(await screen.findByRole("link", { name: "Kết nối Zalo" })).toHaveAttribute(
      "href",
      "/profile",
    );
    expect(screen.queryByRole("button", { name: "Chọn nhóm" })).not.toBeInTheDocument();
  });

  it("asks an owner with an expired link to scan again", async () => {
    zaloLinked("expired");
    mockClassGroup({ ...BOUND, group_id: "g-1", state: "ok" });
    renderCard(true);

    expect(await screen.findByRole("link", { name: "Quét lại mã" })).toHaveAttribute(
      "href",
      "/profile",
    );
    expect(screen.queryByRole("button", { name: "Đổi nhóm" })).not.toBeInTheDocument();
  });
});
