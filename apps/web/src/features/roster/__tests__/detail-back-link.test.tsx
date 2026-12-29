import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { ClassStudentsTab } from "../components/class-students-tab";
import { ContactDetailPage } from "../pages/contact-detail-page";
import { ContactsPage } from "../pages/contacts-page";
import { StudentDetailPage } from "../pages/student-detail-page";
import { StudentsPage } from "../pages/students-page";
import {
  classWithSchedule,
  contactTwoChildren,
  resetRosterStore,
  rosterHandlers,
  studentSiblingOne,
} from "./roster-handlers";

/** A member-shaped `/centers/me` holding exactly `permissions`. */
function asMember(permissions: string[]) {
  server.use(
    http.get(`${API_URL}/centers/me`, () =>
      HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions })),
    ),
  );
}

const studentRoute = { path: "/students/:id", element: <StudentDetailPage /> };
const contactRoute = { path: "/contacts/:id", element: <ContactDetailPage /> };

beforeEach(() => {
  resetRosterStore();
  server.use(...rosterHandlers);
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("StudentDetailPage back link", () => {
  it("returns to the filtered student list it was opened from", async () => {
    const listUrl = `/students?tab=by-class&class_id=${classWithSchedule.id}&q=An`;
    const user = userEvent.setup();
    renderWithProviders(<StudentsPage />, {
      route: listUrl,
      path: "/students",
      extraRoutes: [studentRoute],
    });

    const [studentLink] = await screen.findAllByRole("link", {
      name: studentSiblingOne.full_name,
    });
    await user.click(studentLink!);

    await screen.findByRole("heading", { level: 1, name: studentSiblingOne.full_name });
    expect(screen.getByRole("link", { name: "Quay lại" })).toHaveAttribute("href", listUrl);
  });

  it("returns a member without students.list to the class roster it came from", async () => {
    asMember(["classes.view_all"]);
    const classUrl = `/classes/${classWithSchedule.id}?tab=students`;
    const user = userEvent.setup();
    renderWithProviders(<ClassStudentsTab klass={classWithSchedule} />, {
      route: classUrl,
      path: "/classes/:id",
      extraRoutes: [studentRoute],
    });

    await user.click(await screen.findByRole("link", { name: studentSiblingOne.full_name }));

    await screen.findByRole("heading", { level: 1, name: studentSiblingOne.full_name });
    expect(screen.getByRole("link", { name: "Quay lại" })).toHaveAttribute("href", classUrl);
  });

  it("shows no back link to a member without students.list who opens the URL directly", async () => {
    asMember(["classes.view_all"]);
    renderWithProviders(<StudentDetailPage />, {
      route: `/students/${studentSiblingOne.id}`,
      path: "/students/:id",
    });

    await screen.findByRole("heading", { level: 1, name: studentSiblingOne.full_name });
    expect(screen.queryByRole("link", { name: "Quay lại" })).not.toBeInTheDocument();
  });

  it("falls back to the student list when state.from points off-site", async () => {
    const { router } = renderWithProviders(<div>start</div>, {
      route: "/",
      path: "/",
      extraRoutes: [studentRoute],
    });
    await act(() =>
      router.navigate(`/students/${studentSiblingOne.id}`, {
        state: { from: "//evil.example" },
      }),
    );

    await screen.findByRole("heading", { level: 1, name: studentSiblingOne.full_name });
    expect(screen.getByRole("link", { name: "Quay lại" })).toHaveAttribute("href", "/students");
  });
});

describe("ContactDetailPage back link", () => {
  it("returns to the filtered contacts page it was opened from", async () => {
    const listUrl = "/contacts?q=H%C3%B9ng";
    const user = userEvent.setup();
    renderWithProviders(<ContactsPage />, {
      route: listUrl,
      path: "/contacts",
      extraRoutes: [contactRoute],
    });

    const list = await screen.findByRole("list", { name: "Danh sách người liên hệ" });
    await user.click(
      await within(list).findByRole("link", { name: new RegExp(contactTwoChildren.full_name) }),
    );

    await screen.findByRole("heading", { level: 1, name: contactTwoChildren.full_name });
    expect(screen.getByRole("link", { name: "Quay lại" })).toHaveAttribute("href", listUrl);
  });

  it("returns to the filtered student list when a contact is opened from there", async () => {
    const listUrl = `/students?tab=by-class&class_id=${classWithSchedule.id}`;
    const user = userEvent.setup();
    renderWithProviders(<StudentsPage />, {
      route: listUrl,
      path: "/students",
      extraRoutes: [contactRoute],
    });

    const [contactLink] = await screen.findAllByRole("link", {
      name: contactTwoChildren.full_name,
    });
    await user.click(contactLink!);

    await screen.findByRole("heading", { level: 1, name: contactTwoChildren.full_name });
    expect(screen.getByRole("link", { name: "Quay lại" })).toHaveAttribute("href", listUrl);
  });

  it("defaults to the contacts page", async () => {
    asMember(["students.list", "contacts.view_all"]);
    renderWithProviders(<ContactDetailPage />, {
      route: `/contacts/${contactTwoChildren.id}`,
      path: "/contacts/:id",
    });

    await screen.findByRole("heading", { level: 1, name: contactTwoChildren.full_name });
    expect(screen.getByRole("link", { name: "Quay lại" })).toHaveAttribute("href", "/contacts");
  });

  it("keeps the back link for a viewer without students.list, who may still list contacts", async () => {
    asMember(["contacts.view_all"]);
    renderWithProviders(<ContactDetailPage />, {
      route: `/contacts/${contactTwoChildren.id}`,
      path: "/contacts/:id",
    });

    await screen.findByRole("heading", { level: 1, name: contactTwoChildren.full_name });
    expect(screen.getByRole("link", { name: "Quay lại" })).toHaveAttribute("href", "/contacts");
  });

  it("falls back to the contacts page when state.from points off-site", async () => {
    const { router } = renderWithProviders(<div>start</div>, {
      route: "/",
      path: "/",
      extraRoutes: [contactRoute],
    });
    await act(() =>
      router.navigate(`/contacts/${contactTwoChildren.id}`, {
        state: { from: "//evil.example" },
      }),
    );

    await screen.findByRole("heading", { level: 1, name: contactTwoChildren.full_name });
    expect(screen.getByRole("link", { name: "Quay lại" })).toHaveAttribute("href", "/contacts");
  });
});
