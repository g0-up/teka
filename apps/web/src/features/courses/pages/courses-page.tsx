import { PlusIcon } from "lucide-react";
import { useCallback, useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import { z } from "zod";

import {
  HvBadge,
  HvButton,
  HvCard,
  HvPageHeader,
  HvPagination,
  HvStateBlock,
  hvTableClasses,
  HvTableScroll,
  hvToast,
} from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { useBackState } from "@/lib/hooks/use-back-state";
import { useClampPage, usePageParams, withFirstPage } from "@/lib/hooks/use-page-params";
import { useSearch } from "@/lib/hooks/use-search";
import { cn, formatMoney } from "@/lib/utils";

import { CourseDialog } from "../components/course-dialog";
import { StatusFilterBar, type StatusFilterOption } from "../components/status-filter-bar";
import { useCoursesList } from "../hooks/use-courses";
import { usePathsList } from "../hooks/use-paths";
import {
  copyCourseCode,
  courseStatusLabel,
  courseStatusVariant,
  templateLabel,
} from "../lib/course-labels";
import type { Course } from "../schemas/courses-schemas";
import type { LearningPath } from "../schemas/paths-schemas";

const headCell = hvTableClasses.headCell({ density: "compact" });
const bodyCell = hvTableClasses.cell({ density: "compact" });

/** The prototype's strip: drafts only show under "Tất cả". */
type StatusFilter = "all" | "active" | "archived";

const statusFilterSchema = z.enum(["all", "active", "archived"]).catch("all");

const filters: readonly StatusFilterOption<StatusFilter>[] = [
  { value: "all", label: "Tất cả" },
  { value: "active", label: courseStatusLabel.active },
  { value: "archived", label: courseStatusLabel.archived },
];

/** Course id → the stage names recommending it, across every path. */
function stageNamesByCourse(paths: LearningPath[]): Map<string, string[]> {
  const names = new Map<string, string[]>();
  for (const path of paths) {
    for (const stage of path.stages) {
      for (const course of stage.courses) {
        const held = names.get(course.id) ?? [];
        if (!held.includes(stage.name)) held.push(stage.name);
        names.set(course.id, held);
      }
    }
  }
  return names;
}

/**
 * `/courses` — the prototype's "Khóa học" table. The status filter and the
 * debounced search go to the API and the table pages through the catalog;
 * a filter or search change returns to page 1. The CHẶNG column is read off
 * the learning paths, which embed their stage courses.
 */
export function CoursesPage() {
  const navigate = useNavigate();
  // Detail pages return here with the list's filters intact.
  const backState = useBackState();
  const [searchParams, setSearchParams] = useSearchParams();
  const status: StatusFilter = statusFilterSchema.parse(searchParams.get("status") ?? undefined);
  const { has, isResolved } = useCenterContext();
  const canEdit = has("courses.edit");

  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<Course | null>(null);

  const { page, perPage, setPage, setPerPage } = usePageParams();
  // The search lives in the URL beside the page it resets, so a reload or Back
  // never shows a page of a different list.
  const commitSearch = useCallback(
    (next: string) => {
      setSearchParams(
        (prev) => {
          const params = withFirstPage(new URLSearchParams(prev));
          if (next) {
            params.set("q", next);
          } else {
            params.delete("q");
          }
          return params;
        },
        { replace: true },
      );
    },
    [setSearchParams],
  );
  const { query, setQuery, q } = useSearch(searchParams.get("q") ?? "", commitSearch);

  const list = useCoursesList(
    {
      status: status === "all" ? undefined : status,
      q: q || undefined,
      page,
      per_page: perPage,
      sort: "name",
    },
    isResolved,
  );
  // Each status option shows the size of its whole set, whatever the search or page.
  const allCount = useCoursesList({ per_page: 1 }, isResolved);
  const activeCount = useCoursesList({ status: "active", per_page: 1 }, isResolved);
  const archivedCount = useCoursesList({ status: "archived", per_page: 1 }, isResolved);
  const counts = {
    all: allCount.data?.meta.total,
    active: activeCount.data?.meta.total,
    archived: archivedCount.data?.meta.total,
  };
  // A lookup for the CHẶNG column, not a table: every path, whatever page is on screen.
  const paths = usePathsList({ per_page: 100 }, isResolved && has("paths.read"));
  const stages = stageNamesByCourse(paths.data?.items ?? []);
  const rows = list.data?.items ?? [];
  const meta = list.data?.meta;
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

  return (
    <div className="flex flex-col gap-4">
      <HvPageHeader
        title="Khóa học"
        description="Khóa học gắn một phiên bản chương trình mẫu làm mặc định. Lịch dạy, giáo viên, học phí thuộc khóa/lớp — không thuộc template."
        actions={
          canEdit ? (
            <HvButton onClick={() => setCreating(true)}>
              <PlusIcon aria-hidden="true" className="size-4" />
              Tạo khóa học
            </HvButton>
          ) : undefined
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <StatusFilterBar
          options={filters}
          value={status}
          onValueChange={selectStatus}
          counts={counts}
        />
        <input
          type="search"
          aria-label="Tìm khóa học"
          placeholder="Tìm theo tên, mã khóa học…"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          className="ml-auto w-[240px] rounded-[var(--radius-control)] border-2 border-line-200 bg-white px-3 py-[9px] text-[length:var(--text-xs)] outline-none focus:border-mint-400 max-sm:ml-0 max-sm:w-full"
        />
      </div>

      {!isResolved || list.isPending ? (
        <HvStateBlock state="loading" title="Đang tải khóa học" />
      ) : list.isError ? (
        <HvStateBlock
          state="error"
          title="Không tải được khóa học"
          onRetry={() => void list.refetch()}
        />
      ) : rows.length === 0 ? (
        <HvStateBlock state="empty" title="Không có khóa nào khớp." />
      ) : (
        <HvCard padding="none">
          <HvTableScroll aria-label="Bảng khóa học">
            <table className="w-full min-w-[1000px] table-fixed border-collapse text-left text-[length:var(--text-xs)]">
              <colgroup>
                <col className="w-[44px]" />
                <col className="w-[120px]" />
                <col className="w-[17%]" />
                <col className="w-[9%]" />
                <col className="w-[8%]" />
                <col className="w-[9%]" />
                <col className="w-[9%]" />
                <col className="w-[13%]" />
                <col className="w-[9%]" />
                <col className="w-[130px]" />
              </colgroup>
              <thead>
                <tr>
                  <th className={headCell}>STT</th>
                  <th className={headCell}>Mã</th>
                  <th className={headCell}>Khóa học</th>
                  <th className={headCell}>Chặng</th>
                  <th className={headCell}>Thời lượng</th>
                  <th className={headCell}>Giá/buổi học</th>
                  <th className={headCell}>Lớp đang diễn ra</th>
                  <th className={headCell}>Chương trình mẫu</th>
                  <th className={headCell}>Trạng thái</th>
                  <th className={headCell}>
                    <span className="sr-only">Thao tác</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.map((course, index) => (
                  <tr
                    key={course.id}
                    className="cursor-pointer transition-colors hover:bg-cream-100"
                    onClick={() => void navigate(`/courses/${course.id}`, { state: backState })}
                  >
                    <td className={cn(bodyCell, "font-extrabold text-ink-500")}>
                      {rowOffset + index + 1}
                    </td>
                    <td
                      className={cn(
                        bodyCell,
                        "text-[length:var(--text-2xs)] font-extrabold text-ink-500",
                      )}
                    >
                      {course.code}
                    </td>
                    <td className={cn(bodyCell, "font-extrabold text-ink-900")}>{course.name}</td>
                    <td className={cn(bodyCell, "text-ink-500")}>
                      {stages.get(course.id)?.join(", ") ?? "—"}
                    </td>
                    <td className={cn(bodyCell, "text-ink-700")}>
                      {course.duration_min === null ? "—" : `${course.duration_min} phút`}
                    </td>
                    <td className={cn(bodyCell, "font-bold")}>
                      {formatMoney(course.default_unit_price)}
                    </td>
                    <td
                      className={cn(
                        bodyCell,
                        "font-extrabold",
                        course.classes_running > 0 ? "text-mint-600" : "text-ink-500",
                      )}
                    >
                      {course.classes_running > 0 ? `${course.classes_running} lớp` : "—"}
                    </td>
                    <td className={cn(bodyCell, "text-[length:var(--text-2xs)] text-ink-500")}>
                      {templateLabel(course)}
                    </td>
                    <td className={bodyCell}>
                      <HvBadge variant={courseStatusVariant[course.status]} size="sm">
                        {courseStatusLabel[course.status]}
                      </HvBadge>
                    </td>
                    <td className={bodyCell}>
                      <div className="flex justify-end gap-1.5">
                        <HvButton
                          variant="outline"
                          size="xs"
                          title="Sao chép mã"
                          aria-label={`Sao chép mã ${course.code}`}
                          onClick={(event) => {
                            event.stopPropagation();
                            void copyCourseCode(course.code);
                          }}
                        >
                          Mã
                        </HvButton>
                        {canEdit ? (
                          <HvButton
                            variant="outline"
                            size="xs"
                            aria-label={`Sửa ${course.name}`}
                            onClick={(event) => {
                              event.stopPropagation();
                              setEditing(course);
                            }}
                          >
                            Sửa
                          </HvButton>
                        ) : null}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </HvTableScroll>
        </HvCard>
      )}

      {list.isSuccess && meta && rows.length > 0 ? (
        <HvPagination
          meta={meta}
          label="khóa học"
          onPageChange={setPage}
          onPerPageChange={setPerPage}
          className="px-0"
        />
      ) : null}

      {canEdit ? (
        <>
          <CourseDialog
            mode="create"
            open={creating}
            onOpenChange={setCreating}
            onCreated={(course) => {
              hvToast(`Đã tạo khóa học ${course.code}`);
              void navigate(`/courses/${course.id}`);
            }}
          />
          {editing ? (
            <CourseDialog
              mode="edit"
              course={editing}
              open
              onOpenChange={(next) => {
                if (!next) setEditing(null);
              }}
              onSaved={() => hvToast("Đã lưu thay đổi")}
              onDeleted={(course) => {
                setEditing(null);
                hvToast(`Đã xoá khóa ${course.code}`);
              }}
            />
          ) : null}
        </>
      ) : null}
    </div>
  );
}
