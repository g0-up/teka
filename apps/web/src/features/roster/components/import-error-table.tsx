import { useState } from "react";

import { HvCard, HvPagination, hvTableClasses, HvTableScroll } from "@/components/hv";
import { DEFAULT_PAGE_SIZE, paginateLocal, type PageSize } from "@/lib/hooks/use-page-params";
import { cn } from "@/lib/utils";

import type { ImportErrorsPayload } from "../schemas/import-schemas";

const headCell = hvTableClasses.headCell({ sticky: true });
const bodyCell = hvTableClasses.cell();

/**
 * The whole defect list from a rejected workbook. Nothing was written, so
 * this is a worklist rather than a partial result: the operator fixes every
 * row named here, then re-checks. Sheet and line are shown as their own
 * columns because they are what the operator navigates by in Excel.
 *
 * The list scrolls inside the card and pages locally — a 500-row workbook can
 * produce hundreds of defects, and pushing the "Kiểm tra lại" affordance below
 * the fold makes the page look stuck. The page lives in component state, not
 * the URL, because the payload does not survive a reload; a new payload starts
 * back on page 1.
 */
export function ImportErrorTable({ payload }: { payload: ImportErrorsPayload }) {
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState<PageSize>(DEFAULT_PAGE_SIZE);
  const [shownPayload, setShownPayload] = useState(payload);
  if (shownPayload !== payload) {
    setShownPayload(payload);
    setPage(1);
  }
  const errorPage = paginateLocal(payload.errors, page, perPage);
  const firstIndex = (errorPage.meta.page - 1) * errorPage.meta.per_page;

  return (
    <div className="flex flex-col gap-2">
      <p className="text-[length:var(--text-xs)] text-ink-500">
        File có {payload.errors.length} dòng cần sửa. Chưa có dữ liệu nào được ghi vào hệ thống —
        sửa file rồi kiểm tra lại.
      </p>
      <HvCard padding="none">
        <HvTableScroll aria-label="Bảng các dòng lỗi" className="max-h-[52vh] overflow-auto">
          <table className="w-full min-w-[560px] border-collapse text-left text-[length:var(--text-xs)]">
            <thead>
              <tr>
                <th className={headCell}>Sheet</th>
                <th className={headCell}>Dòng</th>
                <th className={headCell}>Cột</th>
                <th className={headCell}>Lỗi</th>
              </tr>
            </thead>
            <tbody>
              {errorPage.items.map((rowError, index) => (
                // Two defects can share sheet+line+column (a row can fail on
                // more than one rule), so the index is the only stable key.
                <tr
                  key={`${rowError.sheet}-${rowError.line}-${rowError.column ?? ""}-${firstIndex + index}`}
                >
                  <td className={cn(bodyCell, "align-top")}>{rowError.sheet}</td>
                  <td className={cn(bodyCell, "align-top font-extrabold text-ink-900")}>
                    {rowError.line}
                  </td>
                  <td className={cn(bodyCell, "align-top")}>{rowError.column ?? "—"}</td>
                  <td className={cn(bodyCell, "align-top")}>{rowError.message}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </HvTableScroll>
        <HvPagination
          meta={errorPage.meta}
          label="dòng lỗi"
          onPageChange={setPage}
          onPerPageChange={(size) => {
            setPerPage(size);
            setPage(1);
          }}
          className="border-t border-line-100"
        />
      </HvCard>
      {payload.truncated ? (
        <p className="text-[length:var(--text-xs)] text-ink-500">
          Còn {payload.truncated} lỗi nữa chưa hiển thị. Sửa các lỗi trên rồi kiểm tra lại.
        </p>
      ) : null}
    </div>
  );
}
