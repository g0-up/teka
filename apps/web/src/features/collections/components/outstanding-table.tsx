import {
  HvBadge,
  HvCard,
  HvPagination,
  HvStateBlock,
  hvTableClasses,
  HvTableScroll,
  StatusPill,
} from "@/components/hv";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { cn, formatMoney, formatPhoneLocal } from "@/lib/utils";
import { useClampPage, usePageParams } from "@/lib/hooks/use-page-params";

import { useInvoiceActions } from "../hooks/use-invoice-actions";
import { useOutstanding } from "../hooks/use-outstanding";
import { formatDayMonthYear } from "../lib/collections-format";
import type { OutstandingRow } from "../schemas/collections-schemas";
import type { ListOutstandingParams } from "../types/collections-types";

const headCell = hvTableClasses.headCell({ density: "compact" });
const bodyCell = hvTableClasses.cell({ density: "compact" });
const COLUMNS = 6;

export interface OutstandingTableProps {
  /** The URL-held filters without the page, which the table reads itself. */
  filters: Omit<ListOutstandingParams, "page" | "per_page">;
  /** Typed search the debounce has not sent yet: the rows still answer the old one. */
  searchPending?: boolean;
}

/**
 * Every invoice with money left, center-wide, in the API's order: overdue
 * first, then by due date. Paid invoices show only under the "Đã đóng"
 * filter; drafts and voided invoices never do.
 */
export function OutstandingTable({ filters, searchPending = false }: OutstandingTableProps) {
  const { page, perPage, setPage, setPerPage } = usePageParams();
  const query = useOutstanding({ ...filters, page, per_page: perPage });
  useClampPage(query.data?.meta, setPage);

  if (query.isPending) {
    return <HvStateBlock state="loading" title="Đang tải danh sách phiếu…" />;
  }
  if (query.isError) {
    return (
      <HvStateBlock
        state="error"
        title="Không tải được danh sách phiếu"
        description="Kiểm tra kết nối rồi thử lại."
        onRetry={() => void query.refetch()}
      />
    );
  }
  const { items, meta } = query.data;
  if (items.length === 0) {
    return (
      <HvStateBlock
        state="empty"
        title={
          filters.status === "paid" ? "Không có phiếu nào đã đóng." : "Không có phiếu nào còn nợ."
        }
        description="Đổi bộ lọc để xem phiếu khác."
      />
    );
  }

  return (
    <HvCard variant="flat" padding="none" aria-busy={query.isPlaceholderData || searchPending}>
      <HvTableScroll aria-label="Bảng phiếu học phí">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className={headCell}>Học sinh</TableHead>
              <TableHead className={headCell}>Lớp · kỳ</TableHead>
              <TableHead className={headCell}>Hạn</TableHead>
              <TableHead className={cn(headCell, "text-right")}>Còn lại</TableHead>
              <TableHead className={headCell}>Trạng thái</TableHead>
              <TableHead className={headCell}>Thao tác</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((row) => (
              <OutstandingTableRow key={row.invoice_id} row={row} />
            ))}
          </TableBody>
        </Table>
      </HvTableScroll>
      <HvPagination meta={meta} label="phiếu" onPageChange={setPage} onPerPageChange={setPerPage} />
    </HvCard>
  );
}

function rowLabel(row: OutstandingRow): string {
  return `${row.student_name} · ${row.period_label}`;
}

function OutstandingTableRow({ row }: { row: OutstandingRow }) {
  const { buttons, panel } = useInvoiceActions({
    invoiceId: row.invoice_id,
    kind: row.period_kind,
    periodId: row.period_id,
    classId: row.class_id,
    contactId: row.contact_id,
    contactName: row.contact_name,
    studentName: row.student_name,
    label: rowLabel(row),
    outstanding: row.outstanding,
    payable: row.outstanding > 0,
    draft: false,
  });
  const notSent = row.notice_state === "not_sent" || row.notice_state === "changed_after_send";

  return (
    <>
      <TableRow>
        <TableCell className={bodyCell}>
          <p className="font-bold text-ink-900">{row.student_name}</p>
          <p className="text-[length:var(--text-xs)] text-ink-500">
            {row.contact_name}
            {row.phone ? ` · ${formatPhoneLocal(row.phone)}` : ""}
          </p>
        </TableCell>
        <TableCell className={bodyCell}>
          <p className="text-ink-900">{row.class_name ?? "Nhiều lớp"}</p>
          <p className="text-[length:var(--text-xs)] text-ink-500">{row.period_label}</p>
        </TableCell>
        <TableCell className={cn(bodyCell, "whitespace-nowrap")}>
          {row.due_on ? formatDayMonthYear(row.due_on) : "—"}
        </TableCell>
        <TableCell className={cn(bodyCell, "text-right whitespace-nowrap")}>
          <p className="font-display font-bold text-coral-600">{formatMoney(row.outstanding)}</p>
          <p className="text-[length:var(--text-xs)] text-ink-500">
            {formatMoney(row.paid_amount)} / {formatMoney(row.total_due)}
          </p>
        </TableCell>
        <TableCell className={bodyCell}>
          <div className="flex flex-wrap items-center gap-1.5">
            {row.overdue ? (
              <HvBadge variant="danger" size="sm">
                Quá hạn {row.days_overdue} ngày
              </HvBadge>
            ) : (
              <StatusPill status={row.payment_status} />
            )}
            {notSent ? (
              <HvBadge variant="warning" size="sm">
                {row.notice_state === "changed_after_send" ? "Đổi sau khi gửi" : "Chưa gửi"}
              </HvBadge>
            ) : null}
          </div>
        </TableCell>
        <TableCell className={bodyCell}>{buttons}</TableCell>
      </TableRow>
      {panel ? (
        <TableRow>
          <TableCell colSpan={COLUMNS} className={cn(bodyCell, "bg-cream-100")}>
            {panel}
          </TableCell>
        </TableRow>
      ) : null}
    </>
  );
}
