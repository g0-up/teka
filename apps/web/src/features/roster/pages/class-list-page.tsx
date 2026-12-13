import { PlusIcon, RefreshCwIcon } from "lucide-react";
import { useCallback, useState } from "react";
import { useNavigate, useSearchParams } from "react-router";

import { HvButton, HvCard, HvPageHeader, HvPagination, HvStateBlock } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { useBackState } from "@/lib/hooks/use-back-state";
import { useClampPage, usePageParams } from "@/lib/hooks/use-page-params";
import { localTodayIso } from "@/lib/utils";

import type { ListClassesParams } from "../api/classes-api";
import { ClassDialog } from "../components/class-dialog";
import { ClassFilterBar } from "../components/class-filter-bar";
import { ClassStatusChips } from "../components/class-status-chips";
import { ClassTable } from "../components/class-table";
import { useClassesList, useClassStats } from "../hooks/use-classes";
import {
  isClassPhaseView,
  useClassListUrlState,
  type ClassListUrlValues,
} from "../hooks/use-class-list-url-state";
import { canWriteClass } from "../lib/class-permissions";

/**
 * `/classes` — the class catalog. Filters live in the URL; the status chip
 * maps to the API's `phase` filter and "Cần tuyển sinh" to its `recruiting`
 * filter, so every view is filtered server-side. The table pages through the
 * catalog with `page`/`per_page` in the URL; a filter change returns to page
 * 1. `?create=1` opens the create dialog, so other pages can link straight
 * into it.
 */
export function ClassListPage() {
  const navigate = useNavigate();
  // Detail pages return here with the list's filters intact.
  const backState = useBackState();
  const { has, isOwner } = useCenterContext();
  const canCreate = has("classes.create");
  const [searchParams, setSearchParams] = useSearchParams();
  // The URL is the only source of the create dialog's state; without the permission the param is ignored.
  const creating = canCreate && searchParams.get("create") === "1";
  const [editingId, setEditingId] = useState<string | null>(null);
  const { view, q, weekday, shift, set } = useClassListUrlState();
  const { page, perPage, setPage, setPerPage } = usePageParams();
  const today = localTodayIso();

  const params: ListClassesParams = { status: "all", page, per_page: perPage };
  if (isClassPhaseView(view)) {
    params.phase = view;
  }
  if (view === "recruiting") {
    params.recruiting = true;
  }
  if (q !== "") {
    params.q = q;
  }
  if (weekday !== "") {
    params.weekday = Number(weekday);
  }
  if (shift !== "") {
    params.shift = shift;
  }

  const list = useClassesList(params);
  const stats = useClassStats();
  const classes = list.data?.items ?? [];
  const meta = list.data?.meta;
  useClampPage(meta, setPage);
  const filtered = view !== "all" || q !== "" || weekday !== "" || shift !== "";

  function setCreating(open: boolean) {
    const params = new URLSearchParams(searchParams);
    if (open) params.set("create", "1");
    else params.delete("create");
    setSearchParams(params, { replace: true });
  }

  const handleFilterChange = useCallback(
    (partial: Partial<ClassListUrlValues>) => set(partial),
    // `set` is rebuilt every render; the bar keeps the latest one through this callback.
    [set],
  );

  return (
    <div className="flex flex-col gap-3">
      <HvPageHeader
        className="mb-1"
        title="Danh mục lớp"
        description="Theo dõi, tổ chức và quản lý các lớp học của trung tâm."
        actions={
          <>
            <HvButton
              variant="outline"
              size="sm"
              title="Tải lại"
              aria-label="Tải lại"
              onClick={() => {
                void list.refetch();
                void stats.refetch();
              }}
              className="w-11 px-0"
            >
              <RefreshCwIcon
                aria-hidden="true"
                className={list.isFetching ? "size-[18px] animate-spin" : "size-[18px]"}
              />
            </HvButton>
            {canCreate ? (
              <HvButton size="sm" onClick={() => setCreating(true)}>
                <PlusIcon aria-hidden="true" className="size-4" />
                Lớp học
              </HvButton>
            ) : null}
          </>
        }
      />

      <HvCard className="flex flex-col gap-3 px-[18px] py-3.5">
        <ClassFilterBar q={q} weekday={weekday} shift={shift} onChange={handleFilterChange} />
        <ClassStatusChips
          stats={stats.data}
          value={view}
          onChange={(next) => set({ view: next })}
        />
      </HvCard>

      {list.isPending ? (
        <HvStateBlock state="loading" title="Đang tải danh sách lớp" />
      ) : list.isError ? (
        <HvStateBlock
          state="error"
          title="Không tải được danh sách lớp"
          onRetry={() => void list.refetch()}
        />
      ) : (
        <>
          <ClassTable
            classes={classes}
            today={today}
            rowOffset={meta ? (meta.page - 1) * meta.per_page : 0}
            onOpen={(klass) => void navigate(`/classes/${klass.id}`, { state: backState })}
            canEdit={(klass) => canWriteClass(isOwner, klass)}
            onEdit={(klass) => setEditingId(klass.id)}
            emptyLabel={
              filtered
                ? "Không có lớp nào khớp bộ lọc. Đổi bộ lọc hoặc xoá từ khoá."
                : "Chưa có lớp học nào. Tạo lớp đầu tiên bằng nút Lớp học."
            }
          />
          {meta ? (
            <HvPagination
              meta={meta}
              label="lớp học"
              onPageChange={setPage}
              onPerPageChange={setPerPage}
              className="px-0"
            />
          ) : null}
        </>
      )}

      {canCreate ? <ClassDialog open={creating} onOpenChange={setCreating} /> : null}
      {editingId ? (
        <ClassDialog
          mode="edit"
          classId={editingId}
          open
          onOpenChange={(open) => {
            if (!open) setEditingId(null);
          }}
        />
      ) : null}
    </div>
  );
}
