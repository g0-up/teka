import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { API_URL, fail } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { GroupPickerDialog } from "../components/group-picker-dialog";
import { GROUP_LOCKED_FOR_MEMBER, MENTION_ALL_UNAVAILABLE } from "../lib/group-notice-copy";
import { CLASS_ID, makeCandidate, mockClassGroup, OTHER_CLASS_ID } from "./group-notice-handlers";

function renderPicker(open = true) {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(
    <GroupPickerDialog classId={CLASS_ID} open={open} onOpenChange={() => undefined} />,
  );
}

describe("GroupPickerDialog", () => {
  it("does not read the groups until it opens", async () => {
    const api = mockClassGroup({ group_name: null, picked_at: null }, [makeCandidate()]);
    renderPicker(false);

    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(api.calls.candidates).toBe(0);
  });

  it("shows each group's members, role and community badge", async () => {
    mockClassGroup({ group_name: null, picked_at: null }, [
      makeCandidate({ group_id: "g-1", name: "Lớp Văn", role: "deputy", community: true }),
    ]);
    renderPicker();

    const row = await screen.findByRole("listitem", { name: "Lớp Văn" });
    expect(within(row).getByText("24 thành viên · Phó nhóm")).toBeInTheDocument();
    expect(within(row).getByText("Cộng đồng")).toBeInTheDocument();
  });

  it("greys a group bound to another class, names it, and offers no action", async () => {
    mockClassGroup({ group_name: null, picked_at: null }, [
      makeCandidate({
        group_id: "g-2",
        name: "Nhóm lớp Anh",
        bound_class: { id: OTHER_CLASS_ID, name: "Anh văn 3" },
      }),
    ]);
    renderPicker();

    const row = await screen.findByRole("listitem", { name: "Nhóm lớp Anh" });
    expect(within(row).getByText(/Đang gắn với lớp Anh văn 3/)).toBeInTheDocument();
    expect(within(row).getByText(/hãy bỏ gắn ở lớp đó trước/)).toBeInTheDocument();
    expect(within(row).queryByRole("button")).not.toBeInTheDocument();
  });

  it("disables an end-to-end encrypted group", async () => {
    mockClassGroup({ group_name: null, picked_at: null }, [
      makeCandidate({ name: "Nhóm bí mật", e2ee: true, disabled_reason: "e2ee" }),
    ]);
    renderPicker();

    const row = await screen.findByRole("listitem", { name: "Nhóm bí mật" });
    expect(within(row).getByText("Nhóm mã hoá đầu cuối, chưa hỗ trợ")).toBeInTheDocument();
    expect(within(row).queryByRole("button")).not.toBeInTheDocument();
  });

  it("warns on a group where the owner may not mention @All", async () => {
    mockClassGroup({ group_name: null, picked_at: null }, [
      makeCandidate({ name: "Nhóm phụ huynh", role: "member", may_mention_all: false }),
    ]);
    renderPicker();

    const row = await screen.findByRole("listitem", { name: "Nhóm phụ huynh" });
    expect(within(row).getByText(MENTION_ALL_UNAVAILABLE)).toBeInTheDocument();
    expect(within(row).getByRole("button", { name: "Chọn nhóm Nhóm phụ huynh" })).toBeEnabled();
  });

  it("disables a locked group where the owner is a plain member", async () => {
    mockClassGroup({ group_name: null, picked_at: null }, [
      makeCandidate({ name: "Nhóm khoá", role: "member", locked: true, may_mention_all: false }),
    ]);
    renderPicker();

    const row = await screen.findByRole("listitem", { name: "Nhóm khoá" });
    expect(within(row).getByText(GROUP_LOCKED_FOR_MEMBER)).toBeInTheDocument();
    expect(within(row).queryByText(MENTION_ALL_UNAVAILABLE)).not.toBeInTheDocument();
    expect(within(row).queryByRole("button")).not.toBeInTheDocument();
  });

  it.each(["owner", "deputy"] as const)(
    "keeps a locked group pickable for its %s",
    async (role) => {
      mockClassGroup({ group_name: null, picked_at: null }, [
        makeCandidate({ name: "Nhóm khoá", role, locked: true }),
      ]);
      renderPicker();

      const row = await screen.findByRole("listitem", { name: "Nhóm khoá" });
      expect(within(row).queryByText(GROUP_LOCKED_FOR_MEMBER)).not.toBeInTheDocument();
      expect(within(row).getByRole("button", { name: "Chọn nhóm Nhóm khoá" })).toBeEnabled();
    },
  );

  it.each(["GROUP_BOUND", "GROUP_NOT_FOUND"])(
    "reads the groups again after a %s refusal",
    async (code) => {
      const api = mockClassGroup({ group_name: null, picked_at: null }, [
        makeCandidate({ name: "Nhóm Toán" }),
      ]);
      server.use(
        http.put(`${API_URL}/classes/:id/zalo-group`, () =>
          HttpResponse.json(fail(code, "Từ chối"), { status: code === "GROUP_BOUND" ? 409 : 404 }),
        ),
      );
      const user = userEvent.setup();
      renderPicker();

      const row = await screen.findByRole("listitem", { name: "Nhóm Toán" });
      expect(api.calls.candidates).toBe(1);
      await user.click(within(row).getByRole("button", { name: "Chọn nhóm Nhóm Toán" }));

      await waitFor(() => expect(api.calls.candidates).toBe(2));
    },
  );

  it("searches with diacritics folded", async () => {
    mockClassGroup({ group_name: null, picked_at: null }, [
      makeCandidate({ group_id: "g-1", name: "Phụ huynh Hóa 9" }),
      makeCandidate({ group_id: "g-2", name: "Phụ huynh Lý 9" }),
    ]);
    const user = userEvent.setup();
    renderPicker();

    await screen.findByRole("listitem", { name: "Phụ huynh Lý 9" });
    await user.type(screen.getByRole("searchbox", { name: "Tìm nhóm Zalo" }), "hoa");

    expect(screen.getByRole("listitem", { name: "Phụ huynh Hóa 9" })).toBeInTheDocument();
    expect(screen.queryByRole("listitem", { name: "Phụ huynh Lý 9" })).not.toBeInTheDocument();
  });

  it("shows a skeleton while loading, then a timeout with retry", async () => {
    let calls = 0;
    server.use(
      http.get(`${API_URL}/classes/:id/zalo-group/candidates`, () => {
        calls += 1;
        return HttpResponse.json(fail("ZALO_GROUP_LIST_TIMEOUT", "timeout"), { status: 503 });
      }),
    );
    const user = userEvent.setup();
    renderPicker();

    expect(screen.getByText("Đang tải danh sách nhóm…")).toBeInTheDocument();
    expect(
      await screen.findByText("Zalo phản hồi chậm. Hãy thử lại sau ít phút."),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    await screen.findByText("Zalo phản hồi chậm. Hãy thử lại sau ít phút.");
    expect(calls).toBe(2);
  });

  it("explains a rate limit", async () => {
    server.use(
      http.get(`${API_URL}/classes/:id/zalo-group/candidates`, () =>
        HttpResponse.json(fail("TOO_MANY_REQUESTS", "slow down"), { status: 429 }),
      ),
    );
    renderPicker();

    expect(await screen.findByText(/thao tác quá nhiều lần/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
  });
});
