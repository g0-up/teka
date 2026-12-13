import { useState } from "react";
import { Link, useSearchParams } from "react-router";

import { HvBadge, HvButton, HvCard, HvPagination, HvStateBlock } from "@/components/hv";
import { useZaloStatus } from "@/features/zalo";
import { useBackState } from "@/lib/hooks/use-back-state";
import { useClampPage, usePageParams } from "@/lib/hooks/use-page-params";
import { formatMoney, formatPhoneLocal } from "@/lib/utils";

import { useContactMonthlyBalances, useContactsList } from "../hooks/use-contacts";
import { ContactDialog } from "./contact-dialog";
import { ZaloAutoMapDialog } from "./zalo-auto-map-dialog";

const MONTH_PATTERN = /^(\d{4})-(0[1-9]|1[0-2])$/;

function thisMonth(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

interface ContactsTabProps {
  /** The page-level search, already debounced into `?q`; changing it returns to page 1. */
  query: string;
  /** Adding a contact — the owner's alone. */
  canCreate: boolean;
  /** The month's outstanding column — billing.view_all. */
  canSeeDebt: boolean;
  /** Zalo auto-matching writes mappings, which only reports.send may do. */
  canMapZalo: boolean;
}

/**
 * The students page's "Người liên hệ" tab: the center's contacts with phone
 * and child count, plus — for billing.view_all — what each family still owes
 * on the invoices billed for the month picked in `?month=YYYY-MM`. That is
 * the month's own charges only: debt left over from earlier months stays on
 * those months, so the picker reads "Nợ phát sinh tháng".
 */
export function ContactsTab({ query, canCreate, canSeeDebt, canMapZalo }: ContactsTabProps) {
  // Detail pages return here with the list's filters intact.
  const backState = useBackState();
  const [searchParams, setSearchParams] = useSearchParams();
  const [dialogOpen, setDialogOpen] = useState(false);
  const rawMonth = searchParams.get("month") ?? "";
  const month = MONTH_PATTERN.test(rawMonth) ? rawMonth : thisMonth();
  const [year, monthNumber] = month.split("-").map(Number) as [number, number];

  const { page, perPage, setPage, setPerPage } = usePageParams();

  const { data, isPending, isError, refetch } = useContactsList({
    query,
    page,
    per_page: perPage,
  });
  const contacts = data?.items ?? [];
  useClampPage(data?.meta, setPage);

  const { data: balances } = useContactMonthlyBalances(year, monthNumber, canSeeDebt);
  const outstandingByContact = new Map(
    (balances ?? []).map((row) => [row.contact_id, row.outstanding]),
  );

  function setMonth(value: string) {
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (MONTH_PATTERN.test(value)) {
          next.set("month", value);
        } else {
          next.delete("month");
        }
        return next;
      },
      { replace: true },
    );
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        {canSeeDebt ? (
          <label className="flex items-center gap-2 text-[length:var(--text-xs)] font-bold text-ink-700">
            Nợ phát sinh tháng
            <input
              type="month"
              value={month}
              onChange={(event) => setMonth(event.target.value)}
              className="rounded-full border-2 border-line-200 bg-white px-3 py-1.5 text-[length:var(--text-xs)] font-bold text-ink-700 outline-none focus:border-mint-400"
            />
          </label>
        ) : null}
        <div className="ml-auto flex flex-wrap items-center gap-2">
          {canMapZalo ? <ZaloAutoMapButton /> : null}
          {canCreate ? (
            <HvButton size="sm" onClick={() => setDialogOpen(true)}>
              Thêm người liên hệ
            </HvButton>
          ) : null}
        </div>
      </div>

      {isPending ? <HvStateBlock state="loading" title="Đang tải người liên hệ…" /> : null}
      {!isPending && isError ? (
        <HvStateBlock
          state="error"
          title="Không tải được danh sách người liên hệ"
          description="Kiểm tra kết nối rồi thử lại."
          onRetry={() => void refetch()}
        />
      ) : null}
      {!isPending && !isError && contacts.length === 0 ? (
        <HvStateBlock state="empty" title="Không tìm thấy người liên hệ." />
      ) : null}

      <ul className="flex flex-col gap-2" aria-label="Danh sách người liên hệ">
        {contacts.map((contact) => {
          // A family missing from the month's rows owes nothing; a credit
          // (negative) is not debt either.
          const outstanding = outstandingByContact.get(contact.id) ?? 0;
          return (
            <li key={contact.id}>
              <Link to={`/contacts/${contact.id}`} state={backState}>
                <HvCard
                  variant="flat"
                  interactive
                  className="flex flex-wrap items-center justify-between gap-2"
                >
                  <div>
                    <p className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
                      {contact.full_name}
                    </p>
                    <p className="text-[length:var(--text-xs)] text-ink-500">
                      {contact.phone ? formatPhoneLocal(contact.phone) : "—"}
                    </p>
                    {contact.zalo_name ? (
                      <HvBadge variant="success" size="sm" dot className="mt-1">
                        {contact.zalo_name}
                      </HvBadge>
                    ) : null}
                  </div>
                  <div className="flex items-center gap-4 text-[length:var(--text-xs)] text-ink-500">
                    <span>{contact.student_count} học sinh</span>
                    {canSeeDebt ? (
                      <span>
                        Còn nợ:{" "}
                        <span
                          className={
                            outstanding > 0 ? "font-bold text-coral-600" : "font-bold text-ink-700"
                          }
                        >
                          {outstanding > 0 ? formatMoney(outstanding) : "—"}
                        </span>
                      </span>
                    ) : null}
                  </div>
                </HvCard>
              </Link>
            </li>
          );
        })}
      </ul>

      {data ? (
        <HvPagination
          meta={data.meta}
          label="người liên hệ"
          onPageChange={setPage}
          onPerPageChange={setPerPage}
          className="px-0"
        />
      ) : null}

      {canCreate ? <ContactDialog open={dialogOpen} onOpenChange={setDialogOpen} /> : null}
    </div>
  );
}

/**
 * Its own component so the Zalo status query only runs for viewers who may
 * write mappings.
 */
function ZaloAutoMapButton() {
  const [open, setOpen] = useState(false);
  const { data: zaloStatus } = useZaloStatus();
  // The match endpoint needs a live session; "expired" shows the disabled
  // trigger too — re-linking happens on the profile page, not here.
  const zaloReady = zaloStatus?.linked === true && zaloStatus.status === "linked";

  return (
    <>
      <HvButton
        variant="secondary"
        size="sm"
        disabled={!zaloReady}
        title={zaloReady ? undefined : "Kết nối Zalo ở trang Hồ sơ để dùng tính năng này"}
        onClick={() => setOpen(true)}
      >
        Tự động ghép Zalo
      </HvButton>
      {zaloStatus && !zaloReady ? (
        // `title` on the disabled button never surfaces on touch, and phones
        // are the primary device — the reason has to live in the page itself.
        <p className="basis-full text-right text-[length:var(--text-xs)] text-ink-500">
          Muốn tự động ghép?{" "}
          <Link
            to="/profile"
            className="font-bold text-mint-600 underline-offset-4 hover:underline"
          >
            Kết nối Zalo ở trang Hồ sơ
          </Link>{" "}
          trước nhé.
        </p>
      ) : null}
      {/* Mounted only while open: each open runs a fresh scan + lookup. */}
      {open ? <ZaloAutoMapDialog open onOpenChange={setOpen} /> : null}
    </>
  );
}
