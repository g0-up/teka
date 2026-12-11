import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { VersionExercisesTab } from "../components/version-exercises-tab";
import { VersionMaterialsTab } from "../components/version-materials-tab";
import {
  exerciseBai1,
  exerciseBai2,
  getLibraryStore,
  lessonDraftPhanSo,
  libraryHandlers,
  materialSlide,
  materialVideo,
  resetLibraryStore,
  versionToan6Draft,
} from "./library-handlers";

beforeEach(() => {
  resetLibraryStore();
  server.use(...libraryHandlers);
  signInAs(testPrimaryTeacher);
  // The draft's first lesson already links the slide and Bài 1; link the second
  // lesson to both again plus one item of each kind of its own.
  const store = getLibraryStore();
  for (const [position, material] of [materialSlide, materialVideo].entries()) {
    store.materialLinks.push({
      lesson_id: lessonDraftPhanSo.id,
      material_id: material.id,
      shared_with_students: false,
      position: position + 1,
    });
  }
  for (const [position, exercise] of [exerciseBai2, exerciseBai1].entries()) {
    store.exerciseLinks.push({
      lesson_id: lessonDraftPhanSo.id,
      exercise_id: exercise.id,
      group_id: null,
      position: position + 1,
    });
  }
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

function bodyRows(tableLabel: string) {
  return within(screen.getByRole("region", { name: tableLabel }))
    .getAllByRole("row")
    .slice(1);
}

describe("VersionExercisesTab", () => {
  it("lists each exercise once, sorted by title, with the lessons that use it", async () => {
    renderWithProviders(<VersionExercisesTab version={versionToan6Draft} />);

    expect(await screen.findByText(exerciseBai1.title)).toBeInTheDocument();
    const rows = bodyRows("Bảng bài tập của phiên bản");
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent(exerciseBai1.title);
    const used = within(rows[0]!).getByText("2 buổi");
    expect(used).toHaveAttribute("title", "Số tự nhiên, Phân số");
    expect(rows[1]).toHaveTextContent(exerciseBai2.title);
    expect(within(rows[1]!).getByText("1 buổi")).toBeInTheDocument();
  });

  it("matches the search against the code as well as the title", async () => {
    const user = userEvent.setup();
    renderWithProviders(<VersionExercisesTab version={versionToan6Draft} />);
    const search = await screen.findByRole("searchbox", { name: "Tìm bài tập theo tên hoặc mã…" });

    await user.type(search, "bt-0002");
    await waitFor(() => expect(screen.queryByText(exerciseBai1.title)).not.toBeInTheDocument());
    expect(screen.getByText(exerciseBai2.title)).toBeInTheDocument();

    await user.clear(search);
    await user.type(search, "không có");
    expect(await screen.findByText("Không có bài tập nào khớp.")).toBeInTheDocument();
  });
});

describe("VersionMaterialsTab", () => {
  it("lists each material once with its link and usage, searching by title only", async () => {
    const user = userEvent.setup();
    renderWithProviders(<VersionMaterialsTab version={versionToan6Draft} />);

    expect(await screen.findByRole("link", { name: materialSlide.title })).toHaveAttribute(
      "href",
      materialSlide.url,
    );
    const rows = bodyRows("Bảng tài liệu của phiên bản");
    expect(rows).toHaveLength(2);
    expect(within(rows[0]!).getByText("2 buổi")).toBeInTheDocument();
    expect(rows[1]).toHaveTextContent(materialVideo.title);

    const search = screen.getByRole("searchbox", { name: "Tìm tài liệu theo tên…" });
    await user.type(search, "pdf");
    expect(await screen.findByText("Không có tài liệu nào khớp.")).toBeInTheDocument();
  });
});
