import { screen, waitFor, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { ClassDialog } from "../components/class-dialog";
import type { CourseOption } from "../schemas/roster-schemas";
import {
  getTuitionRequestLog,
  resetTuitionRequestLog,
} from "@/features/tuition/__tests__/tuition-handlers";
import {
  classWithSchedule,
  courseOptionToan,
  getRosterStore,
  resetRosterStore,
  rosterHandlers,
} from "./roster-handlers";

const PRICE_LABEL = "Học phí mỗi buổi (₫)";

/** A center member who may create classes but is not the owner. */
const creatorCenterHandler = http.get(`${API_URL}/centers/me`, () =>
  HttpResponse.json(
    ok({
      center_name: "Trung Tâm Bình Minh",
      permissions: ["classes.read", "classes.create"],
    }),
  ),
);

function renderDialog() {
  return renderWithProviders(<ClassDialog open onOpenChange={() => undefined} />, {
    route: "/classes",
    path: "/classes",
  });
}

async function pickCourse(user: ReturnType<typeof userEvent.setup>, label: RegExp) {
  await user.click(screen.getByRole("combobox", { name: "Khóa học" }));
  await user.click(
    await within(await screen.findByRole("listbox")).findByRole("option", { name: label }),
  );
}

async function fillRequiredFields(user: ReturnType<typeof userEvent.setup>, name: string) {
  const dialog = screen.getByRole("dialog", { name: "Tạo lớp mới" });
  await user.type(within(dialog).getByLabelText("Tên lớp"), name);
  await user.click(within(dialog).getByRole("button", { name: "T2" }));
  await user.type(within(dialog).getByLabelText("Giờ học khung 1"), "18:00");
}

function renderEditDialog(onOpenChange = () => undefined) {
  return renderWithProviders(
    <ClassDialog mode="edit" classId={classWithSchedule.id} open onOpenChange={onOpenChange} />,
    { route: "/classes", path: "/classes" },
  );
}

describe("ClassDialog", () => {
  beforeEach(() => {
    resetRosterStore();
    server.use(...rosterHandlers);
    signInAs(testPrimaryTeacher);
  });

  afterEach(() => {
    useAuthStore.getState().clearSession();
  });

  describe("edit mode", () => {
    it("offers a close action when the class no longer exists", async () => {
      const user = userEvent.setup();
      const onOpenChange = vi.fn();
      server.use(
        http.get(`${API_URL}/classes/:id`, () =>
          HttpResponse.json(fail("NOT_FOUND", "class not found"), { status: 404 }),
        ),
      );
      renderEditDialog(onOpenChange);
      expect(await screen.findByText("Không tìm thấy lớp")).toBeInTheDocument();
      await user.click(screen.getByRole("button", { name: "Đóng" }));
      expect(onOpenChange).toHaveBeenCalledWith(false);
    });
  });

  it("offers the active courses and prefills the unit price from the picked course", async () => {
    const user = userEvent.setup();
    renderDialog();
    const combobox = await screen.findByRole("combobox", { name: "Khóa học" });
    await waitFor(() => expect(combobox).toBeEnabled());

    await user.click(combobox);
    const listbox = await screen.findByRole("listbox");
    const toan = await within(listbox).findByRole("option", { name: /Toán 6 nền tảng/ });
    expect(within(listbox).getByRole("option", { name: "Không gắn khóa học" })).toBeInTheDocument();
    await user.click(toan);

    expect(screen.getByLabelText(PRICE_LABEL)).toHaveValue("180.000");
  });

  it("keeps a price the teacher already typed when a course is picked afterwards", async () => {
    const user = userEvent.setup();
    renderDialog();
    await waitFor(() => expect(screen.getByRole("combobox", { name: "Khóa học" })).toBeEnabled());
    const price = screen.getByLabelText(PRICE_LABEL);
    await user.clear(price);
    await user.type(price, "250000");

    await pickCourse(user, /Văn 9 luyện thi/);

    expect(price).toHaveValue("250.000");
  });

  it("re-prefills the price when the course changes and the price was only ever prefilled", async () => {
    const user = userEvent.setup();
    renderDialog();
    await waitFor(() => expect(screen.getByRole("combobox", { name: "Khóa học" })).toBeEnabled());
    const price = screen.getByLabelText(PRICE_LABEL);

    await pickCourse(user, /Toán 6 nền tảng/);
    expect(price).toHaveValue("180.000");
    await pickCourse(user, /Văn 9 luyện thi/);
    expect(price).toHaveValue("200.000");

    await user.clear(price);
    await user.type(price, "250000");
    await pickCourse(user, /Toán 6 nền tảng/);
    expect(price).toHaveValue("250.000");
  });

  it("sends course_id with the create payload and omits it when no course is picked", async () => {
    const user = userEvent.setup();
    renderDialog();
    await waitFor(() => expect(screen.getByRole("combobox", { name: "Khóa học" })).toBeEnabled());
    await fillRequiredFields(user, "Toán 6B");
    await pickCourse(user, /Toán 6 nền tảng/);
    await user.click(screen.getByRole("button", { name: "Tạo lớp" }));

    await waitFor(() => expect(getRosterStore().classes).toHaveLength(2));
    const created = getRosterStore().classes[1]!;
    expect(created.course).toEqual({
      id: courseOptionToan.id,
      code: courseOptionToan.code,
      name: courseOptionToan.name,
    });
    expect(created.default_unit_price).toBe(courseOptionToan.default_unit_price);
  });

  it("creates an unattached class when the course stays blank", async () => {
    const user = userEvent.setup();
    renderDialog();
    await waitFor(() => expect(screen.getByRole("combobox", { name: "Khóa học" })).toBeEnabled());
    await fillRequiredFields(user, "Toán 6C");
    await user.type(screen.getByLabelText(PRICE_LABEL), "150000");
    await user.click(screen.getByRole("button", { name: "Tạo lớp" }));

    await waitFor(() => expect(getRosterStore().classes).toHaveLength(2));
    expect(getRosterStore().classes[1]!.course).toBeNull();
    expect(getRosterStore().classes[1]!.tuition.model).toBe("per_session");
  });

  describe("tuition fields", () => {
    beforeEach(() => {
      resetTuitionRequestLog();
    });

    it("requires a per-session price above zero", async () => {
      const user = userEvent.setup();
      renderDialog();
      await waitFor(() => expect(screen.getByRole("combobox", { name: "Khóa học" })).toBeEnabled());
      await fillRequiredFields(user, "Toán 6C");
      await user.click(screen.getByRole("button", { name: "Tạo lớp" }));

      expect(await screen.findByText("Học phí mỗi buổi phải lớn hơn 0.")).toBeInTheDocument();
      expect(getRosterStore().classes).toHaveLength(1);
    });

    it("lets the owner create a cycle class after previewing its first cycle", async () => {
      const user = userEvent.setup();
      renderDialog();
      await waitFor(() => expect(screen.getByRole("combobox", { name: "Khóa học" })).toBeEnabled());
      const dialog = screen.getByRole("dialog", { name: "Tạo lớp mới" });
      await fillRequiredFields(user, "Toán 6D");
      await user.clear(within(dialog).getByLabelText("Khai giảng"));
      await user.type(within(dialog).getByLabelText("Khai giảng"), "2026-09-21");
      await user.type(within(dialog).getByLabelText(PRICE_LABEL), "150000");

      await user.click(within(dialog).getByRole("radio", { name: /Theo đợt · thu trước/ }));
      expect(
        within(dialog).getByText(
          "Nhập số buổi mỗi đợt và học phí mỗi buổi để xem trước đợt, số tiền và hạn nộp.",
        ),
      ).toBeInTheDocument();
      expect(within(dialog).getByLabelText("Hạn nộp")).toHaveValue(7);
      expect(within(dialog).getByLabelText("Nhắc tạo đợt kế")).toHaveValue(3);

      await user.type(within(dialog).getByLabelText("Số buổi mỗi đợt"), "8");
      expect(within(dialog).getByRole("status", { name: "Học phí mỗi đợt" })).toHaveTextContent(
        "1.200.000",
      );
      // T2 21/09 is the first Monday from the start date; eight Mondays later is 09/11.
      expect(
        await within(dialog).findByText(/Đợt 1 gồm 8 buổi, từ T2 21\/09, học T2/),
      ).toBeInTheDocument();
      expect(within(dialog).getByText(/dự kiến kết thúc T2 09\/11/)).toBeInTheDocument();
      expect(within(dialog).getByText(/hạn nộp T2 28\/09/)).toBeInTheDocument();
      const previewed = getTuitionRequestLog().draftPreviews.at(-1);
      expect(previewed).toMatchObject({
        start_date: "2026-09-21",
        session_count: 8,
        default_unit_price: 150000,
        due_days: 7,
        remind_at: 3,
        schedules: [{ weekday: 1, duration_min: 90 }],
      });

      await user.click(within(dialog).getByRole("button", { name: "Tạo lớp" }));
      await waitFor(() => expect(getRosterStore().classes).toHaveLength(2));
      const created = getRosterStore().classes[1]!;
      expect(created.default_unit_price).toBe(150000);
      expect(created.tuition).toEqual({
        model: "cycle",
        session_count: 8,
        due_days: 7,
        remind_at: 3,
      });
    });

    it("rejects a reminder that is not below the cycle length", async () => {
      const user = userEvent.setup();
      renderDialog();
      await waitFor(() => expect(screen.getByRole("combobox", { name: "Khóa học" })).toBeEnabled());
      const dialog = screen.getByRole("dialog", { name: "Tạo lớp mới" });
      await fillRequiredFields(user, "Toán 6E");
      await user.type(within(dialog).getByLabelText(PRICE_LABEL), "150000");
      await user.click(within(dialog).getByRole("radio", { name: /Theo đợt · thu trước/ }));
      await user.type(within(dialog).getByLabelText("Số buổi mỗi đợt"), "3");
      await user.click(within(dialog).getByRole("button", { name: "Tạo lớp" }));

      expect(
        await within(dialog).findByText(
          "Số buổi còn lại để nhắc phải từ 1 và nhỏ hơn số buổi mỗi đợt.",
        ),
      ).toBeInTheDocument();
      expect(getRosterStore().classes).toHaveLength(1);
    });

    it("shows a member who is not the owner only the price, and creates per-session", async () => {
      const user = userEvent.setup();
      server.use(creatorCenterHandler);
      renderDialog();
      await waitFor(() => expect(screen.getByRole("combobox", { name: "Khóa học" })).toBeEnabled());
      const dialog = screen.getByRole("dialog", { name: "Tạo lớp mới" });
      await waitFor(() =>
        expect(within(dialog).queryByRole("radio", { name: /Theo đợt/ })).not.toBeInTheDocument(),
      );
      await fillRequiredFields(user, "Toán 6F");
      await user.type(within(dialog).getByLabelText(PRICE_LABEL), "120000");
      await user.click(within(dialog).getByRole("button", { name: "Tạo lớp" }));

      await waitFor(() => expect(getRosterStore().classes).toHaveLength(2));
      expect(getRosterStore().classes[1]!.tuition.model).toBe("per_session");
      expect(getTuitionRequestLog().draftPreviews).toHaveLength(0);
    });
  });

  it("searches courses on the server and picks one past the first page, keeping its label", async () => {
    const user = userEvent.setup();
    const catalog: CourseOption[] = Array.from({ length: 25 }, (_, index) => {
      const n = String(index + 1).padStart(2, "0");
      return {
        id: `90000000-0000-4000-8000-0000000003${n}`,
        code: `KH-${n}`,
        name: `Khóa ${n}`,
        default_unit_price: 100000 + index * 1000,
      };
    });
    const queries: (string | null)[] = [];
    server.use(
      http.get(`${API_URL}/courses`, ({ request }) => {
        const params = new URL(request.url).searchParams;
        queries.push(params.get("q"));
        const q = params.get("q") ?? "";
        const perPage = Number(params.get("per_page") ?? 20);
        const matches = catalog.filter((course) => course.name.includes(q));
        return HttpResponse.json(
          ok(matches.slice(0, perPage), listMeta(matches.length, 1, perPage)),
        );
      }),
    );
    renderDialog();
    const combobox = await screen.findByRole("combobox", { name: "Khóa học" });
    expect(queries).toHaveLength(0);

    await user.click(combobox);
    const listbox = await screen.findByRole("listbox");
    await within(listbox).findByRole("option", { name: /Khóa 01/ });
    expect(within(listbox).queryByRole("option", { name: /Khóa 25/ })).not.toBeInTheDocument();

    await user.type(screen.getByRole("searchbox", { name: "Tìm khóa học" }), "25");
    await waitFor(() => expect(queries.at(-1)).toBe("25"));
    const match = await within(listbox).findByRole("option", { name: /Khóa 25/ });
    expect(
      within(listbox).queryByRole("option", { name: "Không gắn khóa học" }),
    ).not.toBeInTheDocument();
    await user.click(match);

    expect(screen.getByLabelText(PRICE_LABEL)).toHaveValue("124.000");
    // The search resets on close; the pick stays named although it is off the first page.
    await waitFor(() => expect(combobox).toHaveTextContent("Khóa 25"));
  });
});
