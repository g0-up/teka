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
  classWithSchedule,
  courseOptionToan,
  getRosterStore,
  resetRosterStore,
  rosterHandlers,
} from "./roster-handlers";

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

    expect(screen.getByLabelText("Học phí / buổi")).toHaveValue("180.000");
  });

  it("keeps a price the teacher already typed when a course is picked afterwards", async () => {
    const user = userEvent.setup();
    renderDialog();
    await waitFor(() => expect(screen.getByRole("combobox", { name: "Khóa học" })).toBeEnabled());
    const price = screen.getByLabelText("Học phí / buổi");
    await user.clear(price);
    await user.type(price, "250000");

    await pickCourse(user, /Văn 9 luyện thi/);

    expect(price).toHaveValue("250.000");
  });

  it("re-prefills the price when the course changes and the price was only ever prefilled", async () => {
    const user = userEvent.setup();
    renderDialog();
    await waitFor(() => expect(screen.getByRole("combobox", { name: "Khóa học" })).toBeEnabled());
    const price = screen.getByLabelText("Học phí / buổi");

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
    await user.click(screen.getByRole("button", { name: "Tạo lớp" }));

    await waitFor(() => expect(getRosterStore().classes).toHaveLength(2));
    expect(getRosterStore().classes[1]!.course).toBeNull();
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

    expect(screen.getByLabelText("Học phí / buổi")).toHaveValue("124.000");
    // The search resets on close; the pick stays named although it is off the first page.
    await waitFor(() => expect(combobox).toHaveTextContent("Khóa 25"));
  });
});
