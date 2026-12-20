import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { CenterGroupNoticeSection } from "../components/center-group-notice-section";
import { ClassGroupNoticeTemplateCard } from "../components/class-group-notice-template-card";
import {
  CLASS_ID,
  makeCenterTemplates,
  makeClassTemplate,
  mockTemplates,
} from "./group-notice-handlers";

function renderClassCard() {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(
    <ClassGroupNoticeTemplateCard classId={CLASS_ID} model="per_session" />,
  );
}

async function classTextarea() {
  return screen.findByRole("textbox", { name: "Mẫu tin của lớp" });
}

beforeEach(() => mockViewport(1024));

describe("GroupNoticeTemplateEditor", () => {
  it("inserts a variable chip at the cursor", async () => {
    mockTemplates();
    const user = userEvent.setup();
    renderClassCard();

    const area = await classTextarea();
    expect(area).toHaveValue("Lớp {ten_lop}");
    area.focus();
    (area as HTMLTextAreaElement).setSelectionRange(4, 4);
    await user.click(screen.getByRole("button", { name: "Chèn Hạn đóng" }));

    expect(area).toHaveValue("Lớp {han_dong}{ten_lop}");
    await user.click(screen.getByRole("button", { name: "Chèn @All" }));
    expect(area).toHaveValue("Lớp {han_dong}@All {ten_lop}");
  });

  it("pads the @All chip only where the next character would glue onto it", async () => {
    mockTemplates(makeCenterTemplates(), makeClassTemplate({ body: "Thông báo" }));
    const user = userEvent.setup();
    renderClassCard();

    const area = (await classTextarea()) as HTMLTextAreaElement;
    area.focus();
    area.setSelectionRange(0, 0);
    await user.click(screen.getByRole("button", { name: "Chèn @All" }));
    expect(area).toHaveValue("@All Thông báo");
    // The caret lands after the padding once the chip hands focus back.
    await waitFor(() => expect(area.selectionStart).toBe("@All ".length));

    area.focus();
    area.setSelectionRange(area.value.length, area.value.length);
    await user.click(screen.getByRole("button", { name: "Chèn @All" }));
    expect(area).toHaveValue("@All Thông báo@All");
  });

  it("says whether the rendered notice mentions @All", async () => {
    mockTemplates(makeCenterTemplates(), makeClassTemplate({ body: "@All Thông báo" }));
    const user = userEvent.setup();
    renderClassCard();

    const preview = await screen.findByRole("region", { name: "Xem trước" });
    expect(await within(preview).findByText("Gắn @All: có")).toBeInTheDocument();

    const area = await classTextarea();
    await user.clear(area);
    await user.click(area);
    await user.paste("@AllThông báo");
    expect(await within(preview).findByText("Gắn @All: không")).toBeInTheDocument();
  });

  it("counts UTF-16 units as the server does and blocks a draft over the limit", async () => {
    mockTemplates(makeCenterTemplates(), makeClassTemplate({ body: "ab", max_units: 5 }));
    const user = userEvent.setup();
    renderClassCard();

    const area = await classTextarea();
    await user.clear(area);
    await user.click(area);
    await user.paste("📌 a");
    expect(screen.getByText("4/5 ký tự")).toBeInTheDocument();

    await user.paste("📌");
    const counter = screen.getByText("6/5 ký tự");
    expect(counter).toHaveClass("text-coral-600");
    expect(screen.getByRole("button", { name: "Lưu mẫu" })).toBeDisabled();
  });

  it("counts a decomposed accent as the composed letter the server stores", async () => {
    mockTemplates(makeCenterTemplates(), makeClassTemplate({ body: "ab", max_units: 5 }));
    const user = userEvent.setup();
    renderClassCard();

    const area = await classTextarea();
    await user.clear(area);
    await user.click(area);
    await user.paste("Ho\u0300a");
    expect(screen.getByText("3/5 ký tự")).toBeInTheDocument();
  });

  it("lists a server problem with its line and disables save", async () => {
    mockTemplates(makeCenterTemplates(), makeClassTemplate(), {
      problemsFor: {
        "{abc}": [
          { line: 2, code: "unknown_variable", variable: "abc", message: "Không có biến {abc}" },
        ],
      },
    });
    const user = userEvent.setup();
    renderClassCard();

    const area = await classTextarea();
    await user.click(area);
    await user.paste("\n{abc}");

    expect(await screen.findByText("Dòng 2: Không có biến {abc}")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Lưu mẫu" })).toBeDisabled();
  });

  it("shows the problems of a refused save and keeps save disabled for that draft", async () => {
    const api = mockTemplates();
    const user = userEvent.setup();
    renderClassCard();

    const area = await classTextarea();
    await user.click(area);
    await user.paste(" {sai}");
    const save = screen.getByRole("button", { name: "Lưu mẫu" });
    await waitFor(() => expect(save).toBeEnabled());
    await user.click(save);

    expect(await screen.findByText("Dòng 1: Không có biến {sai}")).toBeInTheDocument();
    expect(save).toBeDisabled();
    expect(api.classPuts).toEqual(["Lớp {ten_lop} {sai}"]);
  });

  it("saves the class template and shows that the class uses its own", async () => {
    const api = mockTemplates();
    const user = userEvent.setup();
    renderClassCard();

    expect(await screen.findByText(/Đang dùng mẫu của trung tâm/)).toBeInTheDocument();
    const area = await classTextarea();
    await user.click(area);
    await user.paste("!");
    const save = screen.getByRole("button", { name: "Lưu mẫu" });
    await waitFor(() => expect(save).toBeEnabled());
    await user.click(save);

    expect(await screen.findByText(/Đang dùng mẫu riêng của lớp/)).toBeInTheDocument();
    expect(api.classPuts).toEqual(["Lớp {ten_lop}!"]);
    expect(screen.getByRole("button", { name: "Dùng mẫu của trung tâm" })).toBeInTheDocument();
  });

  it("names the period the class editor previews", async () => {
    const api = mockTemplates();
    renderClassCard();

    const preview = await screen.findByRole("region", { name: "Xem trước" });
    expect(await within(preview).findByText("Xem trước với Tháng 12/2026")).toBeInTheDocument();
    expect(within(preview).getByText("Xem trước: Lớp {ten_lop}")).toBeInTheDocument();
    expect(api.previews[0]).toEqual({ classId: CLASS_ID, body: "Lớp {ten_lop}" });
  });

  it("lists only the classes of the tab's model in the center editor", async () => {
    const api = mockTemplates(makeCenterTemplates(), makeClassTemplate(), {
      classes: [
        { id: "c-cycle", name: "Toán đợt", model: "cycle" },
        { id: "c-session", name: "Văn theo buổi", model: "per_session" },
      ],
    });
    const user = userEvent.setup();
    signInAs(testPrimaryTeacher);
    renderWithProviders(<CenterGroupNoticeSection />);

    const select = await screen.findByRole("combobox", { name: "Xem trước với lớp" });
    expect(select).toHaveTextContent("Toán đợt");
    await user.click(select);
    expect(await screen.findByRole("option", { name: "Toán đợt" })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "Văn theo buổi" })).not.toBeInTheDocument();
    await user.keyboard("{Escape}");

    await user.click(screen.getByRole("tab", { name: "Lớp tính theo buổi" }));
    const perSession = await screen.findByRole("combobox", { name: "Xem trước với lớp" });
    await waitFor(() => expect(perSession).toHaveTextContent("Văn theo buổi"));
    await waitFor(() =>
      expect(api.previews.some((preview) => preview.classId === "c-session")).toBe(true),
    );
    expect(
      api.previews.every(
        (preview) => preview.classId !== "c-session" || preview.body?.includes("{thang}"),
      ),
    ).toBe(true);
  });
});
