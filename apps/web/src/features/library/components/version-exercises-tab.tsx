import { hvTableClasses } from "@/components/hv";
import { cn } from "@/lib/utils";

import type { TemplateVersion } from "../schemas/library-schemas";
import { CopyCodeButton } from "./copy-code-button";
import { VersionResourceTab } from "./version-resource-tab";

const bodyCell = hvTableClasses.cell();

const columns = ["Mã", "Tiêu đề bài tập", "Kỹ năng", "Cấp độ"] as const;

/** Read-only roll-up of every exercise used by the version's lessons, deduped, with usage counts. */
export function VersionExercisesTab({ version }: { version: TemplateVersion }) {
  return (
    <VersionResourceTab
      version={version}
      noun="bài tập"
      searchPlaceholder="Tìm bài tập theo tên hoặc mã…"
      itemsOf={(lesson) => lesson.exercises}
      searchFields={(exercise) => [exercise.title, exercise.code]}
      columns={columns}
      renderCells={(exercise) => (
        <>
          <td className={bodyCell}>
            <CopyCodeButton code={exercise.code} />
          </td>
          <td className={cn(bodyCell, "font-bold text-ink-900")}>{exercise.title}</td>
          <td className={cn(bodyCell, "text-ink-700")}>{exercise.skill ?? "—"}</td>
          <td className={cn(bodyCell, "text-ink-700")}>{exercise.level ?? "—"}</td>
        </>
      )}
    />
  );
}
