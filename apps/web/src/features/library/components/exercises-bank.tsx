import { useState } from "react";
import { useSearchParams } from "react-router";

import { HvBadge, HvConfirmDialog, hvTableClasses, hvToast } from "@/components/hv";
import { apiErrorMessage } from "@/lib/api/errors";
import { cn } from "@/lib/utils";

import { useBankFilters } from "../hooks/use-bank-filters";
import { useDeleteExercise, useExercisesList, useSetExerciseStatus } from "../hooks/use-library";
import { usageLabel } from "../lib/library-labels";
import type { Exercise } from "../schemas/library-schemas";
import { CopyCodeButton } from "./copy-code-button";
import { ExerciseDialog } from "./exercise-dialog";
import { BankRowActions, ResourceBank } from "./resource-bank";

const bodyCell = hvTableClasses.cell();

const columns = ["Mã", "Bài tập", "Kỹ năng", "Cấp độ", "Dùng trong", "Trạng thái"] as const;

const copy = {
  noun: "bài tập",
  searchPlaceholder: "Tìm tên hoặc mã bài tập…",
  addLabel: "Soạn bài tập",
  emptyCreateHint: "Soạn bài tập đầu tiên bằng nút Soạn bài tập.",
  tableLabel: "Bảng ngân hàng bài tập",
};

/**
 * The center's exercise bank, same shape as the material bank. Reads an
 * initial `?q=` so the lesson page's "Tìm bài tập theo mã" link
 * (`/library/exercises?q={code}`) lands with the search already filled.
 */
export function ExercisesBank({ canEdit }: { canEdit: boolean }) {
  const [searchParams] = useSearchParams();
  const filters = useBankFilters(searchParams.get("q") ?? "");
  const list = useExercisesList({ ...filters.params, per_page: 100, sort: "title" });
  const remove = useDeleteExercise();
  const setStatus = useSetExerciseStatus();
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<Exercise | null>(null);
  const [deleting, setDeleting] = useState<Exercise | null>(null);

  function toggleStatus(exercise: Exercise) {
    setStatus.mutate(
      { id: exercise.id, active: !exercise.active },
      {
        onSuccess: () => hvToast(exercise.active ? "Đã ngừng bài tập" : "Đã kích hoạt bài tập"),
        onError: (error) =>
          hvToast(apiErrorMessage(error, "Không đổi được trạng thái bài tập."), {
            variant: "danger",
          }),
      },
    );
  }

  return (
    <>
      <ResourceBank
        copy={copy}
        columns={columns}
        filters={filters}
        list={list}
        canEdit={canEdit}
        onAdd={() => setCreating(true)}
      >
        {(rows) =>
          rows.map((exercise) => (
            <tr key={exercise.id} className="transition-colors hover:bg-cream-100">
              <td className={bodyCell}>
                <CopyCodeButton code={exercise.code} />
              </td>
              <td className={cn(bodyCell, "font-extrabold text-ink-900")}>
                {exercise.title}
                <TagsRow tags={exercise.tags} />
              </td>
              <td className={cn(bodyCell, "text-ink-700")}>{exercise.skill ?? "—"}</td>
              <td className={cn(bodyCell, "text-ink-700")}>{exercise.level ?? "—"}</td>
              <td className={cn(bodyCell, "text-ink-500")}>{usageLabel(exercise)}</td>
              <td className={bodyCell}>
                <HvBadge variant={exercise.active ? "success" : "neutral"} size="sm" dot>
                  {exercise.active ? "Hoạt động" : "Ngừng"}
                </HvBadge>
              </td>
              {canEdit ? (
                <BankRowActions
                  item={exercise}
                  inUseHint="Bài tập đang gắn vào buổi học mẫu, ngừng hoạt động thay vì xoá."
                  statusPending={setStatus.isPending}
                  onEdit={() => setEditing(exercise)}
                  onToggleStatus={() => toggleStatus(exercise)}
                  onDelete={() => setDeleting(exercise)}
                />
              ) : null}
            </tr>
          ))
        }
      </ResourceBank>

      {canEdit ? (
        <>
          <ExerciseDialog
            mode="create"
            open={creating}
            onOpenChange={setCreating}
            onCreated={(exercise) => hvToast(`Đã tạo bài tập ${exercise.code}`)}
          />
          {editing ? (
            <ExerciseDialog
              mode="edit"
              exercise={editing}
              open
              onOpenChange={(open) => {
                if (!open) setEditing(null);
              }}
              onSaved={() => hvToast("Đã lưu thay đổi")}
              onDeleted={(exercise) => hvToast(`Đã xoá ${exercise.code}`)}
            />
          ) : null}
          <HvConfirmDialog
            open={deleting !== null}
            onOpenChange={(open) => {
              if (!open) setDeleting(null);
            }}
            title={`Xoá bài tập "${deleting?.title ?? ""}"?`}
            description="Bài tập đang gắn vào một buổi học mẫu sẽ không xoá được."
            confirmLabel="Xoá bài tập"
            tone="danger"
            pending={remove.isPending}
            onConfirm={() => {
              if (!deleting) return;
              remove.mutate(deleting.id, {
                onSuccess: () => {
                  setDeleting(null);
                  hvToast("Đã xoá bài tập");
                },
                onError: (error) => {
                  setDeleting(null);
                  hvToast(apiErrorMessage(error, "Không xoá được bài tập."), { variant: "danger" });
                },
              });
            }}
          />
        </>
      ) : null}
    </>
  );
}

function TagsRow({ tags }: { tags: string[] }) {
  if (tags.length === 0) return null;
  return (
    <p className="mt-0.5 text-[length:var(--text-xs)] font-medium text-ink-500">
      {tags.join(", ")}
    </p>
  );
}
