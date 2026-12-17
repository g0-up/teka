import { SearchIcon } from "lucide-react";
import { useCallback, useMemo } from "react";
import { useSearchParams } from "react-router";

import {
  HvButton,
  HvNotice,
  HvPageHeader,
  HvSegmented,
  type HvSegmentedOption,
  HvSelect,
  type HvSelectOption,
  HvStateBlock,
} from "@/components/hv";
import { Input } from "@/components/ui/input";
import { useCenterContext } from "@/features/center";
import { ClassPickerSelect } from "@/features/roster";
import { withFirstPage } from "@/lib/hooks/use-page-params";
import { useSearch } from "@/lib/hooks/use-search";
import { localTodayIso } from "@/lib/utils";

import { CyclesView } from "../components/cycles-view";
import { OutstandingTable } from "../components/outstanding-table";
import { PeriodModePanel } from "../components/period-mode-panel";
import { useCollectionCycles } from "../hooks/use-collection-cycles";
import { useCollectionPeriods } from "../hooks/use-outstanding";
import {
  invoiceKindSchema,
  paymentStatusSchema,
  type CollectionCycle,
  type InvoiceKind,
  type PaymentStatus,
} from "../schemas/collections-schemas";
import {
  COLLECTIONS_GROUPINGS,
  type CollectionsGrouping,
  type CollectionsView,
} from "../types/collections-types";

type Filter<T extends string> = T | "all";

const viewOptions: readonly HvSegmentedOption<CollectionsView>[] = [
  { value: "cycles", label: "Theo đợt" },
  { value: "all", label: "Tất cả phiếu" },
];

const kindOptions: readonly HvSegmentedOption<Filter<InvoiceKind>>[] = [
  { value: "all", label: "Mọi loại" },
  { value: "teacher_month", label: "Theo tháng" },
  { value: "class_cycle", label: "Theo đợt" },
];

const overdueOptions: readonly HvSegmentedOption<"all" | "true">[] = [
  { value: "all", label: "Mọi hạn" },
  { value: "true", label: "Quá hạn" },
];

function statusOptions(periodMode: boolean): readonly HvSegmentedOption<Filter<PaymentStatus>>[] {
  return [
    // Without a status the outstanding list shows only what is still owed.
    { value: "all", label: periodMode ? "Tất cả" : "Còn nợ" },
    { value: "unpaid", label: "Chưa đóng" },
    { value: "partial", label: "Đóng thiếu" },
    { value: "paid", label: "Đã đóng" },
  ];
}

function parseStatus(raw: string | null): PaymentStatus | undefined {
  const parsed = paymentStatusSchema.safeParse(raw);
  return parsed.success ? parsed.data : undefined;
}

function parseKind(raw: string | null): InvoiceKind | undefined {
  const parsed = invoiceKindSchema.safeParse(raw);
  return parsed.success ? parsed.data : undefined;
}

function parseGroup(raw: string | null): CollectionsGrouping {
  return (COLLECTIONS_GROUPINGS as readonly string[]).includes(raw ?? "")
    ? (raw as CollectionsGrouping)
    : "contact";
}

/**
 * "Thu tiền", center-wide. The owner and `billing.view_all` holders land on
 * the cycles still collecting when the center has any; everyone else, and a
 * center without cycle classes, gets the all-invoices list only. Hiding the
 * cycles view is cosmetic: the API refuses cycle money to anyone else.
 */
export function CollectionsCenterPage() {
  const center = useCenterContext();
  const [searchParams, setSearchParams] = useSearchParams();
  const today = localTodayIso();
  const canSeeCycles = center.isOwner || center.has("billing.view_all");
  const cycles = useCollectionCycles(center.isResolved && canSeeCycles);
  const cycleList = cycles.data ?? [];
  const cyclesAvailable = canSeeCycles && cycleList.length > 0;
  const requested = searchParams.get("view");
  const view: CollectionsView = requested !== "all" && cyclesAvailable ? "cycles" : "all";

  const setParams = useCallback(
    (update: (params: URLSearchParams) => void, options: { replace?: boolean } = {}) => {
      setSearchParams(
        (prev) => {
          const params = new URLSearchParams(prev);
          update(params);
          return params;
        },
        { replace: options.replace ?? true },
      );
    },
    [setSearchParams],
  );

  const deciding = !center.isResolved || (canSeeCycles && cycles.isPending && requested !== "all");

  if (center.isResolved && !center.has("billing.read")) {
    return (
      <div className="flex flex-col gap-4">
        <HvPageHeader title="Thu tiền" />
        <HvStateBlock
          state="empty"
          title="Bạn chưa có quyền xem thu tiền"
          description="Nhờ chủ trung tâm cấp quyền xem học phí."
        />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <HvPageHeader
        title="Thu tiền"
        actions={
          cyclesAvailable ? (
            <HvSegmented
              aria-label="Cách xem"
              options={viewOptions}
              value={view}
              onValueChange={(next) =>
                setParams(
                  (params) => {
                    params.set("view", next);
                    withFirstPage(params);
                  },
                  { replace: false },
                )
              }
            />
          ) : null
        }
      />
      {deciding && !center.isError ? (
        <HvStateBlock state="loading" title="Đang tải trang thu tiền…" />
      ) : view === "cycles" ? (
        <CyclesView
          cycles={cycleList}
          selectedId={searchParams.get("cycle_id") ?? cycleList[0]?.id ?? ""}
          onSelect={(cycleId) =>
            setParams(
              (params) => {
                params.set("view", "cycles");
                params.set("cycle_id", cycleId);
              },
              { replace: false },
            )
          }
          today={today}
        />
      ) : (
        <>
          {canSeeCycles && cycles.isError ? (
            <HvNotice tone="warning" title="Không tải được các đợt đang thu">
              <div className="flex flex-wrap items-center gap-2">
                <span>Danh sách phiếu bên dưới vẫn dùng được.</span>
                <HvButton
                  type="button"
                  size="xs"
                  variant="outline"
                  onClick={() => void cycles.refetch()}
                >
                  Thử lại
                </HvButton>
              </div>
            </HvNotice>
          ) : null}
          <AllInvoicesView
            cycles={cyclesAvailable ? cycleList : []}
            showKind={canSeeCycles}
            setParams={setParams}
          />
        </>
      )}
    </div>
  );
}

interface AllInvoicesViewProps {
  cycles: readonly CollectionCycle[];
  showKind: boolean;
  setParams: (update: (params: URLSearchParams) => void, options?: { replace?: boolean }) => void;
}

const ALL = "all";

/**
 * The all-invoices list with its URL-held filters. A month picked in the
 * period filter switches to period mode: that month's totals grouped by
 * family or by class, as the per-month page showed them.
 */
function AllInvoicesView({ cycles, showKind, setParams }: AllInvoicesViewProps) {
  const [searchParams] = useSearchParams();
  const periods = useCollectionPeriods();
  const periodId = searchParams.get("period_id") ?? "";
  const classId = searchParams.get("class_id") ?? "";
  const status = parseStatus(searchParams.get("status"));
  const kind = showKind ? parseKind(searchParams.get("kind")) : undefined;
  const overdue = searchParams.get("overdue") === "true";
  const group = parseGroup(searchParams.get("group"));
  const monthPeriod = periods.data?.find((period) => period.id === periodId);
  const periodMode = Boolean(monthPeriod);
  const waitingForPeriod = Boolean(periodId) && periods.isPending;
  // Until the periods load, a period_id may name a month (period mode) or a
  // cycle (the list), so neither mode's filters render yet: a picker opened
  // in that gap would unmount under the user once the mode is known.
  const listFilters = !periodMode && !waitingForPeriod;

  const setFilter = useCallback(
    (key: string, value: string | undefined) =>
      setParams((params) => {
        if (value) params.set(key, value);
        else params.delete(key);
        withFirstPage(params);
      }),
    [setParams],
  );
  const search = useSearch(searchParams.get("q") ?? "", (q) => setFilter("q", q || undefined));

  const periodOptions = useMemo<HvSelectOption[]>(() => {
    const months = (periods.data ?? []).map((period) => ({
      value: period.id,
      label: `Tháng ${period.month}/${period.year}`,
      meta: period.teacher_name,
    }));
    const cycleOptions = cycles.map((cycle) => ({
      value: cycle.id,
      label: `${cycle.class_name} · Đợt ${cycle.no}`,
    }));
    return [{ value: ALL, label: "Mọi kỳ" }, ...cycleOptions, ...months];
  }, [periods.data, cycles]);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-3" role="group" aria-label="Bộ lọc phiếu">
        <div className="flex flex-wrap items-center gap-3">
          {listFilters ? (
            <div className="relative w-full sm:w-[260px]">
              <SearchIcon
                aria-hidden="true"
                className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-ink-500"
              />
              <Input
                type="search"
                aria-label="Tìm theo tên hoặc số điện thoại"
                placeholder="Tìm theo tên hoặc số điện thoại"
                value={search.query}
                onChange={(event) => search.setQuery(event.target.value)}
                className="pl-9"
              />
            </div>
          ) : null}
          <HvSelect
            aria-label="Kỳ thu"
            sheetTitle="Kỳ thu"
            searchNoun="kỳ"
            className="w-full sm:w-[240px]"
            options={periodOptions}
            value={periodId || ALL}
            onValueChange={(next) => setFilter("period_id", next === ALL ? undefined : next)}
          />
          {listFilters ? (
            <div className="flex flex-wrap items-center gap-2">
              <ClassPickerSelect
                params={{}}
                selectedId={classId}
                onSelect={(next) => setFilter("class_id", next)}
              />
              {classId ? (
                <HvButton
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setFilter("class_id", undefined)}
                >
                  Bỏ lọc lớp
                </HvButton>
              ) : null}
            </div>
          ) : null}
        </div>
        {waitingForPeriod ? null : (
          <div className="flex flex-wrap items-center gap-3">
            {/* Exactly one status filter applies at a time, so it is a radio group. */}
            <HvSegmented
              aria-label="Lọc theo trạng thái"
              options={statusOptions(periodMode)}
              value={status ?? "all"}
              onValueChange={(next) => setFilter("status", next === "all" ? undefined : next)}
            />
            {listFilters ? (
              <HvSegmented
                aria-label="Lọc theo hạn nộp"
                options={overdueOptions}
                value={overdue ? "true" : "all"}
                onValueChange={(next) => setFilter("overdue", next === "true" ? "true" : undefined)}
              />
            ) : null}
            {listFilters && showKind ? (
              <HvSegmented
                aria-label="Loại phiếu"
                options={kindOptions}
                value={kind ?? "all"}
                onValueChange={(next) => setFilter("kind", next === "all" ? undefined : next)}
              />
            ) : null}
          </div>
        )}
      </div>

      {waitingForPeriod ? (
        <HvStateBlock state="loading" title="Đang tải kỳ thu…" />
      ) : monthPeriod ? (
        <PeriodModePanel
          periodId={monthPeriod.id}
          group={group}
          status={status}
          classId={classId}
          onGroupChange={(next) => setFilter("group", next === "contact" ? undefined : next)}
          onClassChange={(next) => setFilter("class_id", next)}
        />
      ) : (
        <OutstandingTable
          filters={{
            class_id: classId || undefined,
            period_id: periodId || undefined,
            kind,
            status,
            overdue: overdue || undefined,
            q: search.q || undefined,
          }}
          searchPending={search.pending}
        />
      )}
    </div>
  );
}
