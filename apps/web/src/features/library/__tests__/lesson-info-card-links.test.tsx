import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { LessonInfoCard } from "../components/lesson-info-card";
import type { TemplateLesson } from "../schemas/library-schemas";

const lesson: TemplateLesson = {
  id: "lesson-1",
  version_id: "version-1",
  position: 1,
  title: "Unit 1 - Lesson 1",
  mode: "scheduled",
  unit: "Unit 1",
  objectives: "Từ vựng: paper, glue",
  duration_min: 90,
  homework_note:
    "1, Xem lại bài: https://youtu.be/abc123?si=xyz.\n2, Đọc trước (https://example.com/next) nhé",
  material_count: 0,
  exercise_count: 0,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

describe("LessonInfoCard links", () => {
  it("turns URLs in free text into links that open in a new tab", () => {
    render(<LessonInfoCard lesson={lesson} templateId="template-1" editable={false} />);

    const links = screen.getAllByRole("link");
    expect(links.map((link) => link.getAttribute("href"))).toEqual([
      "https://youtu.be/abc123?si=xyz",
      "https://example.com/next",
    ]);
    for (const link of links) {
      expect(link).toHaveAttribute("target", "_blank");
      expect(link).toHaveAttribute("rel", "noopener noreferrer");
    }
  });

  it("keeps the surrounding text, including punctuation after a URL", () => {
    render(<LessonInfoCard lesson={lesson} templateId="template-1" editable={false} />);

    const homework = screen.getByRole("group", { name: "Bài tập về nhà" });
    expect(homework).toHaveTextContent(
      "1, Xem lại bài: https://youtu.be/abc123?si=xyz. 2, Đọc trước (https://example.com/next) nhé",
    );
    expect(screen.getByRole("group", { name: "Mô tả ngắn" })).toHaveTextContent(
      "Từ vựng: paper, glue",
    );
  });
});
