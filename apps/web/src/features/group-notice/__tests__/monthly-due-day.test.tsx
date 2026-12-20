import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { CenterGroupNoticeSection } from "../components/center-group-notice-section";
import { makeCenterTemplates, makeClassTemplate, mockTemplates } from "./group-notice-handlers";

beforeEach(() => mockViewport(1024));

async function openPerSessionTab(user: ReturnType<typeof userEvent.setup>) {
  signInAs(testPrimaryTeacher);
  renderWithProviders(<CenterGroupNoticeSection />);
  await user.click(await screen.findByRole("tab", { name: "Lớp tính theo buổi" }));
}

describe("MonthlyDueDaySelect", () => {
  it("is only on the per-session tab", async () => {
    mockTemplates();
    signInAs(testPrimaryTeacher);
    renderWithProviders(<CenterGroupNoticeSection />);

    await screen.findByRole("tab", { name: "Lớp thu theo đợt" });
    expect(
      screen.queryByRole("combobox", { name: "Hạn đóng học phí theo buổi" }),
    ).not.toBeInTheDocument();
  });

  it("saves day 5, then clears it with Chưa đặt", async () => {
    const api = mockTemplates();
    const user = userEvent.setup();
    await openPerSessionTab(user);

    const select = await screen.findByRole("combobox", { name: "Hạn đóng học phí theo buổi" });
    expect(select).toHaveTextContent("Chưa đặt");
    expect(screen.getByText(/không có dòng hạn đóng/)).toBeInTheDocument();

    await pickOption(user, screen, "Hạn đóng học phí theo buổi", "Ngày 5");
    await waitFor(() => expect(api.dueDays).toEqual([5]));
    expect(await screen.findByText("Đã đặt hạn đóng ngày 5")).toBeInTheDocument();
    await waitFor(() => expect(select).toHaveTextContent("Ngày 5"));

    await pickOption(user, screen, "Hạn đóng học phí theo buổi", "Chưa đặt");
    await waitFor(() => expect(api.dueDays).toEqual([5, null]));
    await waitFor(() => expect(select).toHaveTextContent("Chưa đặt"));
  });

  it("shows a stored day", async () => {
    mockTemplates(makeCenterTemplates({ monthly_due_day: 10 }), makeClassTemplate());
    const user = userEvent.setup();
    await openPerSessionTab(user);

    expect(
      await screen.findByRole("combobox", { name: "Hạn đóng học phí theo buổi" }),
    ).toHaveTextContent("Ngày 10");
  });
});
