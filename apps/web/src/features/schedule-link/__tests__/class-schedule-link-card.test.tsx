import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useState } from "react";
import { describe, expect, it } from "vitest";

import { API_URL, fail } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { ClassScheduleLinkCard } from "../components/class-schedule-link-card";
import { CLASS_ID, makeLink, mockClassScheduleLink, NO_LINK } from "./schedule-link-handlers";

function renderCard(props: { status?: string; endDate?: string | null } = {}) {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(
    <ClassScheduleLinkCard
      classId={CLASS_ID}
      status={props.status ?? "active"}
      endDate={props.endDate ?? null}
    />,
  );
}

describe("ClassScheduleLinkCard", () => {
  it("offers to create a link, then shows it with the no-expiry note", async () => {
    const api = mockClassScheduleLink(NO_LINK, [makeLink()]);
    const user = userEvent.setup();
    renderCard();

    await user.click(await screen.findByRole("button", { name: "Tạo link" }));

    expect(await screen.findByLabelText("Link lịch học")).toHaveValue(
      "https://app.teka.dev/lich/first-token",
    );
    expect(screen.getByText("Không hết hạn vì lớp chưa có ngày kết thúc.")).toBeInTheDocument();
    expect(screen.getByText(/Ai có link đều xem được giờ và phòng học/)).toBeInTheDocument();
    expect(await screen.findByText("Đã tạo link chia sẻ")).toBeInTheDocument();
    expect(api.calls.post).toBe(1);
  });

  it("shows the expiry date of a class with an end date", async () => {
    mockClassScheduleLink(makeLink({ expires_on: "2027-04-03" }));
    renderCard({ endDate: "2027-03-31" });

    expect(
      await screen.findByText("Hết hạn ngày 03/04/2027 (3 ngày sau ngày kết thúc lớp)."),
    ).toBeInTheDocument();
  });

  it("copies the link", async () => {
    mockClassScheduleLink(makeLink());
    const user = userEvent.setup();
    renderCard();

    await user.click(await screen.findByRole("button", { name: "Sao chép" }));

    expect(await screen.findByText("Đã sao chép link")).toBeInTheDocument();
    expect(await navigator.clipboard.readText()).toBe("https://app.teka.dev/lich/first-token");
  });

  it("replaces the link only after a confirmation", async () => {
    const api = mockClassScheduleLink(makeLink(), [
      makeLink({ url: "https://app.teka.dev/lich/second-token" }),
    ]);
    const user = userEvent.setup();
    renderCard();

    await user.click(await screen.findByRole("button", { name: "Đổi link" }));
    expect(screen.getByText(/Link cũ ngừng hoạt động ngay/)).toBeInTheDocument();
    expect(api.calls.post).toBe(0);

    await user.click(screen.getAllByRole("button", { name: "Đổi link" }).at(-1)!);

    await waitFor(() =>
      expect(screen.getByLabelText("Link lịch học")).toHaveValue(
        "https://app.teka.dev/lich/second-token",
      ),
    );
    expect(api.calls.post).toBe(1);
  });

  it("turns sharing off after a confirmation and returns to the empty state", async () => {
    const api = mockClassScheduleLink(makeLink());
    const user = userEvent.setup();
    renderCard();

    await user.click(await screen.findByRole("button", { name: "Tắt chia sẻ" }));
    expect(api.calls.delete).toBe(0);
    await user.click(screen.getAllByRole("button", { name: "Tắt chia sẻ" }).at(-1)!);

    expect(await screen.findByRole("button", { name: "Tạo link" })).toBeInTheDocument();
    expect(screen.queryByLabelText("Link lịch học")).not.toBeInTheDocument();
    expect(api.calls.delete).toBe(1);
  });

  it("shows the server's reason when the class can no longer be shared", async () => {
    mockClassScheduleLink(NO_LINK);
    const user = userEvent.setup();
    renderCard({ status: "archived" });

    await user.click(await screen.findByRole("button", { name: "Tạo link" }));

    expect(
      await screen.findByText("Lớp đã lưu trữ nên không thể chia sẻ lịch học"),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Tạo link" })).toBeInTheDocument();
  });

  it("does not present a stored link as live once it no longer opens", async () => {
    mockClassScheduleLink(makeLink({ active: false, expires_on: "2026-12-10" }));
    renderCard({ endDate: "2026-12-07" });

    expect(await screen.findByText("Link hiện không mở được")).toBeInTheDocument();
    expect(screen.queryByLabelText("Link lịch học")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Sao chép" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Đổi link" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Tắt chia sẻ" })).toBeInTheDocument();
  });

  it("reads the link again when the class's end date changes", async () => {
    const api = mockClassScheduleLink(makeLink());
    function Harness() {
      const [endDate, setEndDate] = useState<string | null>(null);
      return (
        <>
          <button type="button" onClick={() => setEndDate("2027-03-31")}>
            Đặt ngày kết thúc
          </button>
          <ClassScheduleLinkCard classId={CLASS_ID} status="active" endDate={endDate} />
        </>
      );
    }
    signInAs(testPrimaryTeacher);
    const user = userEvent.setup();
    renderWithProviders(<Harness />);
    await screen.findByLabelText("Link lịch học");
    expect(api.calls.get).toBe(1);

    api.link = makeLink({ expires_on: "2027-04-03" });
    await user.click(screen.getByRole("button", { name: "Đặt ngày kết thúc" }));

    expect(await screen.findByText(/Hết hạn ngày 03\/04\/2027/)).toBeInTheDocument();
    expect(api.calls.get).toBe(2);
  });

  it("offers a retry when the link cannot be loaded", async () => {
    server.use(
      http.get(`${API_URL}/classes/:id/schedule-link`, () =>
        HttpResponse.json(fail("INTERNAL_ERROR", "boom"), { status: 500 }),
      ),
    );
    renderCard();

    expect(await screen.findByText("Không tải được link chia sẻ")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
  });
});
