import { PlusIcon } from "lucide-react";
import { Fragment, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { z } from "zod";

import {
  HvBadge,
  HvButton,
  HvCard,
  HvConfirmDialog,
  HvPageHeader,
  HvPagination,
  HvStateBlock,
  hvTableClasses,
  HvTableScroll,
  hvToast,
} from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { apiErrorMessage } from "@/lib/api/errors";
import { useClampPage, usePageParams, withFirstPage } from "@/lib/hooks/use-page-params";
import { cn } from "@/lib/utils";

import { PathDialog } from "../components/path-dialog";
import { StageCoursesDialog } from "../components/stage-courses-dialog";
import { StageDialog } from "../components/stage-dialog";
import { StatusFilterBar, type StatusFilterOption } from "../components/status-filter-bar";
import { useDeleteStage, usePathsList, useReorderStages } from "../hooks/use-paths";
import { pathStatusLabel, pathStatusVariant } from "../lib/path-labels";
import { pathStatusSchema, type LearningPath, type Stage } from "../schemas/paths-schemas";

const headCell = hvTableClasses.headCell({ density: "compact" });
const bodyCell = hvTableClasses.cell({ density: "compact" });

type StatusFilter = "all" | z.infer<typeof pathStatusSchema>;

const statusFilterSchema = z.union([z.literal("all"), pathStatusSchema]).catch("all");

const filters: readonly StatusFilterOption<StatusFilter>[] = [
  { value: "all", label: "Tất cả" },
  { value: "draft", label: pathStatusLabel.draft },
  { value: "active", label: pathStatusLabel.active },
  { value: "archived", label: pathStatusLabel.archived },
];

/** Dashed pill/box for the inline add affordances of the stage list. */
const dashedAddClassName =
  "border-dashed border-line-300 bg-transparent font-extrabold text-mint-600 hover:border-mint-400 hover:bg-mint-50 disabled:cursor-not-allowed disabled:opacity-50";

/** Square icon variant of the outline row action (reorder and delete a stage). */
const stepButtonClassName = "w-8 px-0 text-[length:var(--text-body-sm)]";

/** Distinct courses across the path's stages — a course may sit in two stages. */
function courseCount(path: LearningPath): number {
  return new Set(path.stages.flatMap((stage) => stage.courses.map((course) => course.id))).size;
}

/**
 * `/paths` — the prototype's "Lộ trình học" table. The status filter goes to
 * the API and the table pages through the paths, returning to page 1 on a
 * filter change; each option shows its count. Each row expands into its
 * stages, which are managed in place.
 */
export function LearningPathsPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const status: StatusFilter = statusFilterSchema.parse(searchParams.get("status") ?? undefined);
  const { has, isResolved } = useCenterContext();
  const canEdit = has("paths.edit");
  const canOpenCourse = has("courses.read");

  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<LearningPath | null>(null);
  const [open, setOpen] = useState<Record<string, boolean>>({});

  const { page, perPage, setPage, setPerPage } = usePageParams();
  const list = usePathsList(
    {
      status: status === "all" ? undefined : status,
      page,
      per_page: perPage,
      sort: "name",
    },
    isResolved,
  );
  const rows = list.data?.items ?? [];
  const meta = list.data?.meta;
  // Each status option shows the size of its whole set, whatever the page.
  const allCount = usePathsList({ per_page: 1 }, isResolved);
  const draftCount = usePathsList({ status: "draft", per_page: 1 }, isResolved);
  const activeCount = usePathsList({ status: "active", per_page: 1 }, isResolved);
  const archivedCount = usePathsList({ status: "archived", per_page: 1 }, isResolved);
  const counts = {
    all: allCount.data?.meta.total,
    draft: draftCount.data?.meta.total,
    active: activeCount.data?.meta.total,
    archived: archivedCount.data?.meta.total,
  };
  useClampPage(meta, setPage);
  // Rows before this page, read off the page on screen so STT keeps counting.
  const rowOffset = meta ? (meta.page - 1) * meta.per_page : 0;

  function selectStatus(next: StatusFilter) {
    const params = withFirstPage(new URLSearchParams(searchParams));
    if (next === "all") {
      params.delete("status");
    } else {
      params.set("status", next);
    }
    setSearchParams(params, { replace: true });
  }

  function toggle(id: string) {
    setOpen((current) => ({ ...current, [id]: !current[id] }));
  }

  return (
    <div className="flex flex-col gap-4">
      <HvPageHeader
        title="Lộ trình học"
        description="Starters → Movers → KET → PET. Một lộ trình gồm nhiều chặng, mỗi chặng chứa các khóa học."
        actions={
          canEdit ? (
            <HvButton onClick={() => setCreating(true)}>
              <PlusIcon aria-hidden="true" className="size-4" />
              Tạo lộ trình
            </HvButton>
          ) : undefined
        }
      />

      <StatusFilterBar
        options={filters}
        value={status}
        onValueChange={selectStatus}
        counts={counts}
      />

      {!isResolved || list.isPending ? (
        <HvStateBlock state="loading" title="Đang tải lộ trình học" />
      ) : list.isError ? (
        <HvStateBlock
          state="error"
          title="Không tải được lộ trình học"
          onRetry={() => void list.refetch()}
        />
      ) : rows.length === 0 ? (
        <HvStateBlock state="empty" title="Không có lộ trình nào ở trạng thái này." />
      ) : (
        <HvCard padding="none">
          <HvTableScroll aria-label="Bảng lộ trình học">
            <table className="w-full min-w-[760px] table-fixed border-collapse text-left text-[length:var(--text-xs)]">
              <colgroup>
                <col className="w-[56px]" />
                <col className="w-[34%]" />
                <col className="w-[20%]" />
                <col className="w-[13%]" />
                <col className="w-[13%]" />
                <col className="w-[200px]" />
              </colgroup>
              <thead>
                <tr>
                  <th className={headCell}>STT</th>
                  <th className={headCell}>Tên lộ trình</th>
                  <th className={headCell}>Trạng thái</th>
                  <th className={headCell}>Số chặng</th>
                  <th className={headCell}>Khóa học</th>
                  <th className={headCell}>
                    <span className="sr-only">Thao tác</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.map((path, index) => {
                  const expanded = Boolean(open[path.id]);
                  return (
                    <Fragment key={path.id}>
                      <tr
                        className="cursor-pointer transition-colors hover:bg-cream-100"
                        onClick={() => toggle(path.id)}
                      >
                        <td className={cn(bodyCell, "font-extrabold text-ink-500")}>
                          {rowOffset + index + 1}
                        </td>
                        <td className={cn(bodyCell, "font-extrabold text-ink-900")}>{path.name}</td>
                        <td className={bodyCell}>
                          <HvBadge variant={pathStatusVariant[path.status]} size="sm">
                            {pathStatusLabel[path.status]}
                          </HvBadge>
                        </td>
                        <td className={cn(bodyCell, "font-bold")}>{path.stage_count}</td>
                        <td className={cn(bodyCell, "font-bold")}>{courseCount(path)}</td>
                        <td className={bodyCell}>
                          <div className="flex justify-end gap-1">
                            {canEdit ? (
                              <HvButton
                                variant="outline"
                                size="xs"
                                aria-label={`Sửa ${path.name}`}
                                onClick={(event) => {
                                  event.stopPropagation();
                                  setEditing(path);
                                }}
                              >
                                Sửa
                              </HvButton>
                            ) : null}
                            <HvButton
                              variant="outline"
                              size="xs"
                              aria-expanded={expanded}
                              aria-label={`${expanded ? "Thu gọn" : "Quản lý chặng"} ${path.name}`}
                              onClick={(event) => {
                                event.stopPropagation();
                                toggle(path.id);
                              }}
                            >
                              {expanded ? "Thu gọn ▴" : "Quản lý chặng ▾"}
                            </HvButton>
                          </div>
                        </td>
                      </tr>
                      {expanded ? (
                        <tr>
                          <td colSpan={6} className="bg-cream-50 px-[18px] pt-1.5 pb-4">
                            <PathStages
                              path={path}
                              canEdit={canEdit}
                              canOpenCourse={canOpenCourse}
                            />
                          </td>
                        </tr>
                      ) : null}
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          </HvTableScroll>
        </HvCard>
      )}

      {list.isSuccess && meta && rows.length > 0 ? (
        <HvPagination
          meta={meta}
          label="lộ trình học"
          onPageChange={setPage}
          onPerPageChange={setPerPage}
          className="px-0"
        />
      ) : null}

      {canEdit ? (
        <>
          <PathDialog
            mode="create"
            open={creating}
            onOpenChange={setCreating}
            onCreated={(path) => {
              hvToast(`Đã tạo lộ trình ${path.code}`);
              setOpen((current) => ({ ...current, [path.id]: true }));
            }}
          />
          {editing ? (
            <PathDialog
              mode="edit"
              path={editing}
              open
              onOpenChange={(next) => {
                if (!next) setEditing(null);
              }}
              onSaved={() => hvToast("Đã lưu thay đổi")}
              onDeleted={(path) => hvToast(`Đã xoá lộ trình ${path.name}`)}
            />
          ) : null}
        </>
      ) : null}
    </div>
  );
}

interface PathStagesProps {
  path: LearningPath;
  canEdit: boolean;
  canOpenCourse: boolean;
}

/** The expanded row: one line per stage plus the "Thêm chặng" affordance. */
function PathStages({ path, canEdit, canOpenCourse }: PathStagesProps) {
  const reorder = useReorderStages(path.id);
  const [addingStage, setAddingStage] = useState(false);

  function move(index: number, delta: number) {
    const ids = path.stages.map((stage) => stage.id);
    const target = index + delta;
    if (target < 0 || target >= ids.length) return;
    [ids[index], ids[target]] = [ids[target]!, ids[index]!];
    reorder.mutate(ids, {
      onError: (error) =>
        hvToast(apiErrorMessage(error, "Không sắp xếp được chặng."), { variant: "danger" }),
    });
  }

  return (
    <div className="flex flex-col gap-2">
      {path.stages.length === 0 && !canEdit ? (
        <p className="py-2 text-[length:var(--text-xs)] font-bold text-ink-500">
          Lộ trình chưa có chặng nào.
        </p>
      ) : null}
      {path.stages.map((stage, index) => (
        <StageRow
          key={stage.id}
          pathId={path.id}
          stage={stage}
          number={index + 1}
          canEdit={canEdit}
          canOpenCourse={canOpenCourse}
          isFirst={index === 0}
          isLast={index === path.stages.length - 1}
          moving={reorder.isPending}
          onMoveUp={() => move(index, -1)}
          onMoveDown={() => move(index, 1)}
        />
      ))}
      {canEdit ? (
        <>
          <button
            type="button"
            className={cn(
              dashedAddClassName,
              "inline-flex items-center gap-1.5 rounded-[var(--radius-sm)] border-2 px-3.5 py-[9px] text-[length:var(--text-2xs)]",
            )}
            onClick={() => setAddingStage(true)}
          >
            <PlusIcon aria-hidden="true" className="size-4" />
            Thêm chặng
          </button>
          <StageDialog
            mode="create"
            pathId={path.id}
            open={addingStage}
            onOpenChange={setAddingStage}
          />
        </>
      ) : null}
    </div>
  );
}

interface StageRowProps {
  pathId: string;
  stage: Stage;
  number: number;
  canEdit: boolean;
  canOpenCourse: boolean;
  isFirst: boolean;
  isLast: boolean;
  moving: boolean;
  onMoveUp: () => void;
  onMoveDown: () => void;
}

function StageRow({
  pathId,
  stage,
  number,
  canEdit,
  canOpenCourse,
  isFirst,
  isLast,
  moving,
  onMoveUp,
  onMoveDown,
}: StageRowProps) {
  const removeStage = useDeleteStage(pathId);
  const [renaming, setRenaming] = useState(false);
  const [picking, setPicking] = useState(false);
  const [deleting, setDeleting] = useState(false);

  return (
    <div
      role="group"
      aria-label={`Chặng ${number}: ${stage.name}`}
      className="flex flex-wrap items-center gap-3 rounded-2xl bg-cream-100 px-3.5 py-2.5"
    >
      <span
        aria-hidden="true"
        className="flex size-[30px] flex-none items-center justify-center rounded-full bg-mint-400 font-display text-[length:var(--text-body-sm)] font-extrabold text-on-brand"
      >
        {number}
      </span>
      {canEdit ? (
        <button
          type="button"
          title="Đổi tên chặng"
          className="w-[120px] text-left text-[length:var(--text-body-sm)] font-extrabold text-ink-900 hover:text-mint-600"
          onClick={() => setRenaming(true)}
        >
          {stage.name}
        </button>
      ) : (
        <span className="w-[120px] text-[length:var(--text-body-sm)] font-extrabold text-ink-900">
          {stage.name}
        </span>
      )}
      <div className="flex min-w-[160px] flex-1 flex-wrap gap-1.5">
        {stage.courses.map((course) => {
          const chipClassName = cn(
            "inline-flex items-center rounded-full px-2.5 py-1 text-[length:var(--text-2xs)] font-extrabold",
            course.status === "active" ? "bg-mint-50 text-mint-600" : "bg-cream-200 text-ink-500",
          );
          const label = `${course.code} · ${course.name}`;
          return canOpenCourse ? (
            <Link key={course.id} to={`/courses/${course.id}`} className={chipClassName}>
              {label}
            </Link>
          ) : (
            <span key={course.id} className={chipClassName}>
              {label}
            </span>
          );
        })}
        {canEdit ? (
          <button
            type="button"
            aria-label={`Thêm khóa vào ${stage.name}`}
            className={cn(
              dashedAddClassName,
              "inline-flex items-center gap-1 rounded-full border-[1.5px] px-2.5 py-1 text-[length:var(--text-2xs)]",
            )}
            onClick={() => setPicking(true)}
          >
            <PlusIcon aria-hidden="true" className="size-3.5" />
            Khóa
          </button>
        ) : null}
      </div>
      {canEdit ? (
        <div className="flex gap-1">
          <HvButton
            variant="outline"
            size="xs"
            className={stepButtonClassName}
            aria-label={`Đưa ${stage.name} lên`}
            disabled={isFirst || moving}
            onClick={onMoveUp}
          >
            ↑
          </HvButton>
          <HvButton
            variant="outline"
            size="xs"
            className={stepButtonClassName}
            aria-label={`Đưa ${stage.name} xuống`}
            disabled={isLast || moving}
            onClick={onMoveDown}
          >
            ↓
          </HvButton>
          <HvButton
            variant="danger-outline"
            size="xs"
            title="Xoá chặng"
            aria-label={`Xoá chặng ${stage.name}`}
            className={stepButtonClassName}
            onClick={() => setDeleting(true)}
          >
            ×
          </HvButton>
        </div>
      ) : null}

      {canEdit ? (
        <>
          <StageDialog
            mode="edit"
            pathId={pathId}
            stage={stage}
            open={renaming}
            onOpenChange={setRenaming}
          />
          <StageCoursesDialog
            pathId={pathId}
            stage={stage}
            open={picking}
            onOpenChange={setPicking}
          />
          <HvConfirmDialog
            open={deleting}
            onOpenChange={setDeleting}
            title={`Xoá chặng "${stage.name}"?`}
            description="Các chặng sau được đánh số lại. Khóa học vẫn giữ nguyên trong danh sách khóa học."
            confirmLabel="Xoá chặng"
            tone="danger"
            pending={removeStage.isPending}
            onConfirm={() =>
              removeStage.mutate(stage.id, {
                onSuccess: () => setDeleting(false),
                onError: (error) => {
                  setDeleting(false);
                  hvToast(apiErrorMessage(error, "Không xoá được chặng."), { variant: "danger" });
                },
              })
            }
          />
        </>
      ) : null}
    </div>
  );
}
