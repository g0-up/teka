import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { API_URL, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { GroupNoticeSendAction } from "../components/group-notice-send-action";
import { sendFailureCopy } from "../lib/group-notice-copy";
import type { NoticePreview } from "../schemas/group-notice-schemas";
import {
  CLASS_ID,
  makeCenterTemplates,
  makeClassTemplate,
  makeRecord,
  mockClassGroup,
  mockSend,
  mockTemplates,
  PERIOD_ID,
} from "./group-notice-handlers";

const GROUP = "Phụ huynh lớp Toán 5A";
const RENDERED = "@All Học phí Tháng 12/2026 lớp Toán 5A: 1.200.000đ";
/** What the dialog's preview shows for the class template of the fixture. */
const PREVIEW_TEXT = "Xem trước: Lớp {ten_lop}";

function bound(period?: NoticePreview["period"]) {
  mockClassGroup({
    group_id: "g-1",
    group_name: GROUP,
    picked_at: "2026-12-19T03:00:00Z",
    state: "ok",
  });
  return mockTemplates(makeCenterTemplates(), makeClassTemplate(), { period });
}

function renderAction(isOwner = true) {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(
    <GroupNoticeSendAction classId={CLASS_ID} periodId={PERIOD_ID} isOwner={isOwner} />,
  );
}

async function openDialog(user: ReturnType<typeof userEvent.setup>, periodLabel = "Tháng 12/2026") {
  await user.click(await screen.findByRole("button", { name: "Gửi vào nhóm Zalo" }));
  const dialog = await screen.findByRole("dialog", { name: "Gửi thông báo vào nhóm Zalo" });
  await within(dialog).findByText(`Thông báo ${periodLabel}`);
  await waitFor(() => expect(within(dialog).getByRole("button", { name: "Gửi" })).toBeEnabled());
  return dialog;
}

/**
 * Refused before the notice is rendered: the server sends no details, so the
 * dialog can only show its own preview.
 */
const REFUSED_BEFORE_RENDER = new Set([
  "GROUP_NOT_BOUND",
  "ZALO_NOT_LINKED",
  "ZALO_LINK_EXPIRED",
  "ZALO_SLOW_TRY_AGAIN",
  "PERIOD_MODEL_MISMATCH",
  "TEMPLATE_INVALID",
  "NOTHING_ISSUED",
  "MONTH_NOT_CLOSED",
]);

/** A refusal shaped as the server answers it: rendered text only once rendered. */
function refusal(code: string, extra: Record<string, unknown> = {}, status = 409) {
  if (REFUSED_BEFORE_RENDER.has(code)) {
    return { status, code, details: Object.keys(extra).length > 0 ? extra : undefined };
  }
  return { status, code, details: { rendered_text: RENDERED, ...extra } };
}

/** A send route that answers only once `release` is called. */
function heldSend() {
  let release: () => void = () => undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  server.use(
    http.post(`${API_URL}/classes/:id/group-notices`, async () => {
      await gate;
      return HttpResponse.json(ok(makeRecord({ id: "r-held" })), { status: 201 });
    }),
  );
  return { release };
}

describe("GroupNoticeSendAction", () => {
  it("renders nothing for a non-owner", async () => {
    bound();
    renderAction(false);

    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });

  it("links to the class page when no group is bound", async () => {
    mockClassGroup({ group_name: null, picked_at: null, state: "ok" });
    renderAction();

    expect(await screen.findByRole("link", { name: "Chọn nhóm cho lớp" })).toHaveAttribute(
      "href",
      `/classes/${CLASS_ID}`,
    );
    expect(screen.queryByRole("button", { name: "Gửi vào nhóm Zalo" })).not.toBeInTheDocument();
  });
});

describe("GroupNoticeSendDialog", () => {
  it("shows the group, preview and history, then sends", async () => {
    bound();
    const api = mockSend(
      [{ record: makeRecord({ id: "r-new" }) }],
      [makeRecord({ status: "failed", error_code: "ZALO_NOT_DELIVERED" })],
    );
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    expect(within(dialog).getByText(`Nhóm: ${GROUP}`)).toBeInTheDocument();
    expect(within(dialog).getByTestId("group-notice-text")).toHaveTextContent(PREVIEW_TEXT);
    const history = within(dialog).getByRole("region", { name: "Lịch sử gửi" });
    expect(await within(history).findByText("Không gửi được")).toBeInTheDocument();

    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));

    expect(await screen.findByText(`Đã gửi thông báo vào nhóm ${GROUP}`)).toBeInTheDocument();
    expect(api.bodies).toEqual([{ period_id: PERIOD_ID, resend: false }]);
  });

  it.each([
    ["ALREADY_SENT", "Gửi lại thông báo?", /đã được gửi vào nhóm lúc 19\/12\/2026 10:00/],
    ["OUTCOME_UNKNOWN", "Kiểm tra nhóm trước", /Hãy mở nhóm Zalo kiểm tra trước/],
  ])("%s asks to confirm, then posts resend", async (code, title, message) => {
    bound();
    const api = mockSend([
      refusal(code, { previous_at: "2026-12-19T03:00:00Z", record_id: "r-1" }),
      { record: makeRecord({ id: "r-2" }) },
    ]);
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));

    const confirm = await screen.findByRole("dialog", { name: title });
    expect(within(confirm).getByText(message)).toBeInTheDocument();
    expect(within(dialog).getByText("Đã có lượt gửi trước")).toBeInTheDocument();
    expect(within(dialog).queryByText("Chưa gửi được")).not.toBeInTheDocument();
    await user.click(within(confirm).getByRole("button", { name: "Gửi lại" }));

    expect(await screen.findByText(`Đã gửi thông báo vào nhóm ${GROUP}`)).toBeInTheDocument();
    expect(api.bodies).toEqual([
      { period_id: PERIOD_ID, resend: false },
      { period_id: PERIOD_ID, resend: true },
    ]);
  });

  it.each([
    "SEND_IN_PROGRESS",
    "ZALO_BUSY_DM_RUN",
    "ZALO_BUSY_GROUP",
    "ZALO_ACCOUNT_CHANGED",
    "GROUP_UNAVAILABLE",
    "GROUP_E2EE",
    "GROUP_LOCKED",
    "MENTION_NOT_ALLOWED",
    "ZALO_NOT_DELIVERED",
  ])("%s shows its message and the copy box with the server's text", async (code) => {
    bound();
    mockSend([refusal(code)]);
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));

    expect(await within(dialog).findByText(sendFailureCopy(code).message)).toBeInTheDocument();
    expect(within(dialog).getByTestId("group-notice-text")).toHaveTextContent(RENDERED);
    expect(within(dialog).getByRole("button", { name: "Sao chép" })).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Đã gửi tay" })).toBeInTheDocument();
  });

  it.each(["ZALO_NOT_LINKED", "ZALO_LINK_EXPIRED", "ZALO_SLOW_TRY_AGAIN"])(
    "%s before the render falls back to the preview for the copy box",
    async (code) => {
      bound();
      mockSend([refusal(code, {}, code === "ZALO_SLOW_TRY_AGAIN" ? 503 : 409)]);
      const user = userEvent.setup();
      renderAction();

      const dialog = await openDialog(user);
      await user.click(within(dialog).getByRole("button", { name: "Gửi" }));

      expect(await within(dialog).findByText(sendFailureCopy(code).message)).toBeInTheDocument();
      expect(within(dialog).getByTestId("group-notice-text")).toHaveTextContent(PREVIEW_TEXT);
      expect(within(dialog).getByRole("button", { name: "Sao chép" })).toBeInTheDocument();
      expect(within(dialog).getByRole("button", { name: "Đã gửi tay" })).toBeInTheDocument();
    },
  );

  it.each([
    ["GROUP_NOT_BOUND", 409],
    ["NOTHING_ISSUED", 409],
    ["MONTH_NOT_CLOSED", 409],
    ["PERIOD_MODEL_MISMATCH", 422],
    ["TEMPLATE_INVALID", 422],
    ["NOT_FOUND", 404],
  ])("%s offers neither copy nor a manual record", async (code, status) => {
    bound();
    mockSend([refusal(code, {}, status)]);
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));

    expect(await within(dialog).findByText(sendFailureCopy(code).message)).toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Sao chép" })).not.toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Đã gửi tay" })).not.toBeInTheDocument();
  });

  it("points a refused template to the template editors", () => {
    expect(sendFailureCopy("TEMPLATE_INVALID").message).toMatch(/sửa mẫu tin/);
  });

  it.each([
    [
      "a cycle with nothing issued",
      { id: PERIOD_ID, kind: "cycle", label: "Đợt 3", issued: false, closed: false },
      "NOTHING_ISSUED",
    ],
    [
      "a month not closed yet",
      { id: PERIOD_ID, kind: "month", label: "Tháng 12/2026", issued: true, closed: false },
      "MONTH_NOT_CLOSED",
    ],
  ] as const)("disables sending for %s and says why", async (_name, period, code) => {
    bound(period);
    const api = mockSend([{ record: makeRecord() }]);
    const user = userEvent.setup();
    renderAction();

    await user.click(await screen.findByRole("button", { name: "Gửi vào nhóm Zalo" }));
    const dialog = await screen.findByRole("dialog", { name: "Gửi thông báo vào nhóm Zalo" });
    await within(dialog).findByText(`Thông báo ${period.label}`);

    expect(within(dialog).getByText(sendFailureCopy(code).message)).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Gửi" })).toBeDisabled();
    expect(within(dialog).queryByRole("button", { name: "Sao chép" })).not.toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Đã gửi tay" })).not.toBeInTheDocument();
    expect(api.bodies).toEqual([]);
  });

  it("treats a send with no answer as unknown and only points to the history", async () => {
    bound();
    const api = mockSend([{ network: true }]);
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await waitFor(() => expect(api.historyReads).toBeGreaterThanOrEqual(1));
    const readsBefore = api.historyReads;
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));

    expect(await within(dialog).findByText("Chưa rõ kết quả gửi")).toBeInTheDocument();
    expect(within(dialog).getByText(/xem lịch sử gửi bên dưới/)).toBeInTheDocument();
    expect(within(dialog).queryByText("Chưa gửi được")).not.toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Sao chép" })).not.toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Đã gửi tay" })).not.toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Thử lại" })).not.toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Xem kết quả" })).toBeInTheDocument();
    await waitFor(() => expect(api.historyReads).toBeGreaterThan(readsBefore));
    expect(api.manual).toEqual([]);
  });

  it("treats a proxy error with no envelope as unknown", async () => {
    bound();
    const api = mockSend([]);
    server.use(
      http.post(`${API_URL}/classes/:id/group-notices`, () =>
        HttpResponse.text("Gateway Timeout", { status: 504 }),
      ),
    );
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));

    expect(await within(dialog).findByText("Chưa rõ kết quả gửi")).toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Sao chép" })).not.toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Đã gửi tay" })).not.toBeInTheDocument();
    expect(api.manual).toEqual([]);
  });

  it("cannot be closed while a send is running", async () => {
    bound();
    mockSend([]);
    const held = heldSend();
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));
    expect(await within(dialog).findByRole("button", { name: "Đang gửi…" })).toBeDisabled();

    await user.keyboard("{Escape}");
    expect(screen.getByRole("dialog", { name: "Gửi thông báo vào nhóm Zalo" })).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Đóng hộp thoại" }));
    expect(screen.getByRole("dialog", { name: "Gửi thông báo vào nhóm Zalo" })).toBeInTheDocument();

    held.release();
    expect(await screen.findByText(`Đã gửi thông báo vào nhóm ${GROUP}`)).toBeInTheDocument();
    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", { name: "Gửi thông báo vào nhóm Zalo" }),
      ).not.toBeInTheDocument(),
    );
  });

  it("reads the preview again each time it opens, whatever the app's cache time", async () => {
    const api = bound();
    mockSend([]);
    const user = userEvent.setup();
    const { queryClient } = renderAction();
    queryClient.setDefaultOptions({ queries: { retry: false, staleTime: 30_000 } });

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Đóng" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    await openDialog(user);

    await waitFor(() => expect(api.previews).toHaveLength(2));
  });

  it("copies the text and records the manual send", async () => {
    bound();
    const api = mockSend([refusal("GROUP_LOCKED", {}, 422)]);
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));
    await user.click(await within(dialog).findByRole("button", { name: "Sao chép" }));
    expect(await screen.findByText("Đã sao chép")).toBeInTheDocument();
    expect(await navigator.clipboard.readText()).toBe(RENDERED);

    await user.click(within(dialog).getByRole("button", { name: "Đã gửi tay" }));
    expect(await screen.findByText("Đã ghi nhận gửi tay")).toBeInTheDocument();
    expect(api.manual).toEqual([{ period_id: PERIOD_ID }]);
  });

  it("keeps the dialog open when a send is still running at manual record time", async () => {
    bound();
    const api = mockSend(
      [refusal("GROUP_LOCKED", {}, 422)],
      [],
      [refusal("SEND_IN_PROGRESS", { rendered_text: "Bản đang được gửi" })],
    );
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));
    await within(dialog).findByText(sendFailureCopy("GROUP_LOCKED").message);
    await waitFor(() => expect(api.historyReads).toBeGreaterThanOrEqual(2));
    const readsBefore = api.historyReads;

    await user.click(within(dialog).getByRole("button", { name: "Đã gửi tay" }));

    expect(
      await within(dialog).findByText(sendFailureCopy("SEND_IN_PROGRESS").message),
    ).toBeInTheDocument();
    expect(within(dialog).getByTestId("group-notice-text")).toHaveTextContent("Bản đang được gửi");
    expect(within(dialog).getByRole("button", { name: "Xem kết quả" })).toBeInTheDocument();
    await waitFor(() => expect(api.historyReads).toBeGreaterThan(readsBefore));
    expect(screen.queryByText("Đã ghi nhận gửi tay")).not.toBeInTheDocument();
    expect(api.manual).toHaveLength(1);
  });

  it("tells the two busy codes apart and links a DM run to the send pages", async () => {
    bound();
    const api = mockSend([refusal("ZALO_BUSY_DM_RUN"), refusal("ZALO_BUSY_GROUP")]);
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));
    expect(await within(dialog).findByText(/lượt gửi tin riêng cho phụ huynh/)).toBeInTheDocument();
    expect(
      within(dialog).getByRole("link", { name: "Xem các lượt gửi tin riêng" }),
    ).toHaveAttribute("href", "/reports");

    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));
    expect(await within(dialog).findByText(/đang gửi một thông báo nhóm khác/)).toBeInTheDocument();
    expect(within(dialog).queryByText(/lượt gửi tin riêng cho phụ huynh/)).not.toBeInTheDocument();
    expect(sendFailureCopy("ZALO_BUSY_GROUP").message).not.toBe(
      sendFailureCopy("ZALO_BUSY_DM_RUN").message,
    );
    expect(api.bodies).toHaveLength(2);
  });

  it("retries a slow Zalo from the retry button", async () => {
    bound();
    const api = mockSend([refusal("ZALO_SLOW_TRY_AGAIN", {}, 503), { record: makeRecord() }]);
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));
    await user.click(await within(dialog).findByRole("button", { name: "Thử lại" }));

    expect(await screen.findByText(`Đã gửi thông báo vào nhóm ${GROUP}`)).toBeInTheDocument();
    await waitFor(() => expect(api.bodies).toHaveLength(2));
    expect(api.bodies.every((body) => !body.resend)).toBe(true);
  });

  it("keeps a confirmed resend when retrying after the account was busy", async () => {
    bound();
    const api = mockSend([
      refusal("ALREADY_SENT", { previous_at: "2026-12-19T03:00:00Z" }),
      refusal("ZALO_BUSY_GROUP"),
      { record: makeRecord({ id: "r-2" }) },
    ]);
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));
    const confirm = await screen.findByRole("dialog", { name: "Gửi lại thông báo?" });
    await user.click(within(confirm).getByRole("button", { name: "Gửi lại" }));
    await user.click(await within(dialog).findByRole("button", { name: "Thử lại" }));

    expect(await screen.findByText(`Đã gửi thông báo vào nhóm ${GROUP}`)).toBeInTheDocument();
    expect(api.bodies).toEqual([
      { period_id: PERIOD_ID, resend: false },
      { period_id: PERIOD_ID, resend: true },
      { period_id: PERIOD_ID, resend: true },
    ]);
  });

  it("says another send of this notice is running", async () => {
    bound();
    mockSend([refusal("SEND_IN_PROGRESS")]);
    const user = userEvent.setup();
    renderAction();

    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("button", { name: "Gửi" }));

    expect(
      await within(dialog).findByText(/Một lượt gửi khác của thông báo này đang chạy/),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Xem kết quả" })).toBeInTheDocument();
  });
});
