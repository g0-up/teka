import {
  BookMarkedIcon,
  BookOpenIcon,
  ClipboardCheckIcon,
  ContactRoundIcon,
  EllipsisIcon,
  FolderOpenIcon,
  GraduationCapIcon,
  HistoryIcon,
  IdCardIcon,
  KanbanIcon,
  LayoutTemplateIcon,
  ListChecksIcon,
  MailPlusIcon,
  RouteIcon,
  ShieldCheckIcon,
  SlidersHorizontalIcon,
  TagsIcon,
  type LucideProps,
} from "lucide-react";
import { createContext, useContext, useState, type ComponentType } from "react";
import { Outlet, Link, useLocation } from "react-router";

import {
  HvCheckIcon,
  HvFileIcon,
  HvHomeIcon,
  HvModal,
  HvSendIcon,
  HvUsersIcon,
  HvWalletIcon,
} from "@/components/hv";
import { useCurrentPeriod } from "@/features/billing";
import { useCenterContext } from "@/features/center";
import { usePendingSessions } from "@/features/dashboard/hooks/use-dashboard";
import { usePendingPlanCount } from "@/features/teaching";
import { cn } from "@/lib/utils";

import { memberRoleLabel, shortCenterName } from "./center-labels";
import { DashboardTopbar, type Crumb } from "./dashboard-topbar";

interface NavEntry {
  label: string;
  /** Null while a period-scoped route's id has not resolved yet — renders disabled. */
  to: string | null;
  Icon: ComponentType<LucideProps>;
  pending?: boolean;
  /**
   * Effective permission key gating the entry — the same key the route's API
   * enforces, so a narrowed role never sees an entry that only 403s. Unset
   * means visible to every member (e.g. Tổng quan, Lời mời nhận lớp).
   */
  perm?: string;
  /**
   * Shown to the center owner alone, for pages whose API is owner-only and
   * has no permission key. The page still guards its own route.
   */
  ownerOnly?: boolean;
  /** Keeps a direct tab in the phone's bottom bar; every other entry goes to the Thêm sheet. */
  primaryTab?: boolean;
  /**
   * Route families beyond `to` that still light the entry up — e.g. the
   * per-period send page opened from the period list the entry links to.
   */
  activePrefixes?: readonly string[];
  /**
   * A route family the entry owns for the breadcrumb only (never the nav
   * highlight): a past period's page under a period-scoped entry, even before
   * the current period resolves and `to` is still null.
   */
  family?: string;
}

interface NavGroup {
  /** Null for the ungrouped leading entries (Tổng quan, Công việc). */
  header: string | null;
  entries: NavEntry[];
}

interface Nav {
  /** The groups this viewer sees; a group with no visible entry is dropped. */
  groups: NavGroup[];
  /**
   * Route bases of every declared entry without a bottom tab, whether or not
   * this viewer sees it: a page opened by link must still light the Thêm tab.
   */
  overflowBases: string[];
}

/**
 * The one declaration of the nav, rendered by the sidebar, the icon rail, the
 * bottom bar and the Thêm sheet: Tổng quan and Công việc ungrouped, then Dạy
 * học / Đào tạo / Tài chính / Học liệu / Quản trị. Entries carrying a `perm`
 * or `ownerOnly` render only after `/centers/me` resolves in their favor —
 * rendering optimistically would flash entries a narrowed role then loses.
 * The period-scoped Chốt sổ builds its link once `useCurrentPeriod` resolves
 * rather than routing through a redirect page, since no
 * `/billing/current`-style route exists.
 */
function useNav(): Nav {
  const { data: period } = useCurrentPeriod();
  const { data: pendingSessionsResponse } = usePendingSessions();
  const { isOwner, isResolved, has } = useCenterContext();
  const pendingPlanCount = usePendingPlanCount();
  const periodId = period?.id ?? null;
  const hasPending = (pendingSessionsResponse?.total ?? 0) > 0;

  const declared: NavGroup[] = [
    {
      header: null,
      entries: [
        { label: "Tổng quan", to: "/", Icon: HvHomeIcon, primaryTab: true },
        { label: "Công việc", to: "/tasks", Icon: KanbanIcon, perm: "tasks.list" },
      ],
    },
    {
      header: "Dạy học",
      entries: [
        {
          label: "Điểm danh",
          to: "/sessions",
          Icon: HvCheckIcon,
          pending: hasPending,
          perm: "sessions.list",
          primaryTab: true,
        },
        { label: "Sổ lớp", to: "/classbook", Icon: BookOpenIcon, perm: "teaching.read" },
        {
          label: "Duyệt giáo án",
          to: "/lesson-plans",
          Icon: ClipboardCheckIcon,
          pending: pendingPlanCount > 0,
          perm: "teaching.review_queue",
        },
      ],
    },
    {
      header: "Đào tạo",
      entries: [
        {
          label: "Học sinh",
          to: "/students",
          Icon: HvUsersIcon,
          perm: "students.list",
        },
        {
          label: "Phụ huynh",
          to: "/contacts",
          Icon: ContactRoundIcon,
          perm: "contacts.view_all",
        },
        { label: "Lớp học", to: "/classes", Icon: BookMarkedIcon, perm: "classes.list" },
        // No perm: every member can receive an invitation, and the API
        // already scopes the list to the caller's own rows.
        { label: "Lời mời nhận lớp", to: "/class-invitations", Icon: MailPlusIcon },
      ],
    },
    {
      header: "Tài chính",
      entries: [
        {
          label: "Chốt sổ",
          to: periodId ? `/billing/${periodId}` : null,
          family: "/billing",
          Icon: HvFileIcon,
          perm: "billing.read",
        },
        // Opens the period list rather than one period, so it never waits on
        // the current period; each period's send page still lights it up. The
        // whole notifications surface enforces reports.send.
        {
          label: "Gửi thông báo",
          to: "/reports",
          Icon: HvSendIcon,
          perm: "reports.send",
          activePrefixes: ["/notifications"],
        },
        // The center-wide collections page needs no period: it lists every
        // invoice with money left, and a month is one of its filters.
        {
          label: "Thu tiền",
          to: "/collections",
          Icon: HvWalletIcon,
          perm: "billing.read",
          primaryTab: true,
        },
        { label: "Danh mục thu", to: "/billing-catalog", Icon: TagsIcon, ownerOnly: true },
        {
          label: "Cấu hình học phí",
          to: "/billing-settings",
          Icon: SlidersHorizontalIcon,
          ownerOnly: true,
        },
      ],
    },
    {
      header: "Học liệu",
      entries: [
        { label: "Lộ trình học", to: "/paths", Icon: RouteIcon, perm: "paths.read" },
        { label: "Khóa học", to: "/courses", Icon: GraduationCapIcon, perm: "courses.read" },
        {
          label: "Chương trình mẫu",
          to: "/library",
          Icon: LayoutTemplateIcon,
          perm: "library.read",
        },
        {
          label: "Ngân hàng nội dung",
          to: "/library/materials",
          Icon: FolderOpenIcon,
          perm: "library.read",
        },
        {
          label: "Ngân hàng bài tập",
          to: "/library/exercises",
          Icon: ListChecksIcon,
          perm: "library.read",
        },
      ],
    },
    {
      header: "Quản trị",
      entries: [
        { label: "Nhân sự", to: "/center", Icon: IdCardIcon, ownerOnly: true },
        {
          label: "Phân quyền",
          to: "/center/permissions",
          Icon: ShieldCheckIcon,
          ownerOnly: true,
        },
        { label: "Nhật ký hoạt động", to: "/audit", Icon: HistoryIcon, perm: "audit.read" },
      ],
    },
  ];

  const isVisible = ({ perm, ownerOnly }: NavEntry) =>
    (!ownerOnly || (isResolved && isOwner)) && (!perm || (isResolved && has(perm)));

  return {
    groups: filterEntries(declared, isVisible),
    overflowBases: declared
      .flatMap((group) => group.entries)
      .filter((entry) => !entry.primaryTab)
      .flatMap(({ to, family, activePrefixes = [] }) => [to, family, ...activePrefixes])
      .filter((base) => base != null),
  };
}

/** Keeps the matching entries; a group left empty renders no bare header. */
function filterEntries(groups: NavGroup[], keep: (entry: NavEntry) => boolean): NavGroup[] {
  return groups
    .map((group) => ({ ...group, entries: group.entries.filter(keep) }))
    .filter((group) => group.entries.length > 0);
}

/**
 * Every concrete (non-null) nav destination, so a parent entry can tell when
 * the current path belongs to a deeper sibling entry instead. Defaults to empty
 * so an item rendered outside the layout still resolves active by exact match.
 */
const NavPathsContext = createContext<readonly string[]>([]);

const covers = (pathname: string, base: string) =>
  pathname === base || pathname.startsWith(`${base}/`);

/**
 * Active-state for a nav entry with "most specific wins": a parent entry
 * (/students) covers its whole subtree, but a deeper sibling destination
 * (/students/import) owns that branch and claims the highlight there — which
 * `NavLink`'s prefix matching cannot express without also dropping the parent
 * on genuine children like /students/:id.
 */
function isNavActive(
  pathname: string,
  paths: readonly string[],
  to: string | null,
  activePrefixes?: readonly string[],
): boolean {
  if (!to) {
    return false;
  }
  if (to === "/") {
    return pathname === "/";
  }
  if (activePrefixes?.some((prefix) => covers(pathname, prefix))) {
    return true;
  }
  if (!covers(pathname, to)) {
    return false;
  }
  return !paths.some((other) => other.length > to.length && covers(pathname, other));
}

function useNavActive(to: string | null, activePrefixes?: readonly string[]): boolean {
  const { pathname } = useLocation();
  const paths = useContext(NavPathsContext);
  return isNavActive(pathname, paths, to, activePrefixes);
}

/**
 * The top bar's location: the entry the nav itself highlights, else the
 * period-scoped entry whose family covers the route, else the account pages.
 * Routes outside every visible entry get no breadcrumb rather than a guess.
 */
function useCrumb(groups: NavGroup[], paths: readonly string[]): Crumb | null {
  const { pathname } = useLocation();
  const located = groups.flatMap((group) =>
    group.entries.map((entry) => ({ group: group.header, entry })),
  );
  const match =
    located.find(({ entry }) => isNavActive(pathname, paths, entry.to, entry.activePrefixes)) ??
    located.find(({ entry }) => entry.family && covers(pathname, entry.family));
  if (match) {
    return { group: match.group, label: match.entry.label };
  }
  if (covers(pathname, "/profile")) {
    return { group: "Tài khoản", label: "Hồ sơ giáo viên" };
  }
  return null;
}

function PendingDot() {
  return <span className="absolute -right-0.5 -top-0.5 size-2 rounded-full bg-coral-400" />;
}

interface SidebarNavItemProps extends NavEntry {
  /** 32px rows for the lg sidebar, which is driven by a pointer; the touch sheet keeps 40px. */
  dense?: boolean;
  onNavigate?: () => void;
}

function SidebarNavItem({
  to,
  label,
  Icon,
  pending,
  activePrefixes,
  dense,
  onNavigate,
}: SidebarNavItemProps) {
  const active = useNavActive(to, activePrefixes);
  const rowClassName = cn(
    "flex items-center gap-3 rounded-[14px] px-3 text-[14px]",
    dense ? "h-8" : "py-[10px]",
  );
  if (!to) {
    return (
      <span aria-disabled="true" className={cn(rowClassName, "cursor-not-allowed text-ink-300")}>
        <Icon className="size-5" />
        <span className="font-display font-bold">{label}</span>
      </span>
    );
  }
  return (
    <Link
      to={to}
      onClick={onNavigate}
      aria-current={active ? "page" : undefined}
      className={cn(
        rowClassName,
        "relative transition-colors",
        active ? "bg-mint-50 text-mint-600" : "text-ink-500 hover:bg-cream-100",
      )}
    >
      <span className="relative">
        <Icon className="size-5" />
        {pending ? <PendingDot /> : null}
      </span>
      <span className="font-display font-bold">{label}</span>
    </Link>
  );
}

/** One labelled group of rows, shared by the lg sidebar and the Thêm sheet. */
function NavSection({
  group,
  dense,
  onNavigate,
}: {
  group: NavGroup;
  dense?: boolean;
  onNavigate?: () => void;
}) {
  return (
    <div
      role={group.header ? "group" : undefined}
      aria-label={group.header ?? undefined}
      className={cn("flex flex-col", dense ? "gap-0.5" : "gap-1")}
    >
      {group.header ? (
        <p
          aria-hidden
          className={cn(
            "px-3 pb-1 text-[11px] font-extrabold uppercase tracking-[0.8px] text-ink-500",
            dense ? "pt-3" : "pt-3.5",
          )}
        >
          {group.header}
        </p>
      ) : null}
      {group.entries.map((entry) => (
        <SidebarNavItem key={entry.label} {...entry} dense={dense} onNavigate={onNavigate} />
      ))}
    </div>
  );
}

function RailNavItem({ to, label, Icon, pending, activePrefixes }: NavEntry) {
  const active = useNavActive(to, activePrefixes);
  if (!to) {
    return (
      <span
        aria-disabled="true"
        title={label}
        className="flex size-12 cursor-not-allowed items-center justify-center rounded-[14px] text-ink-300"
      >
        <Icon className="size-5" />
      </span>
    );
  }
  return (
    <Link
      to={to}
      title={label}
      aria-label={label}
      aria-current={active ? "page" : undefined}
      className={cn(
        "relative flex size-12 items-center justify-center rounded-[14px] transition-colors",
        active ? "bg-mint-50 text-mint-600" : "text-ink-500 hover:bg-cream-100",
      )}
    >
      <Icon className="size-5" />
      {pending ? <PendingDot /> : null}
    </Link>
  );
}

function BottomTabItem({ to, label, Icon, pending, activePrefixes }: NavEntry) {
  const active = useNavActive(to, activePrefixes);
  if (!to) {
    return (
      <span
        aria-disabled="true"
        className="flex min-h-[56px] flex-1 cursor-not-allowed flex-col items-center justify-center gap-1 px-1 text-center text-[11px] text-ink-300"
      >
        <Icon className="size-5" />
        <span className="w-full truncate">{label}</span>
      </span>
    );
  }
  return (
    <Link
      to={to}
      aria-current={active ? "page" : undefined}
      className={cn(
        "flex min-h-[56px] flex-1 flex-col items-center justify-center gap-1 px-1 text-center text-[11px] font-semibold",
        active ? "text-mint-600" : "text-ink-500",
      )}
    >
      <span className="relative">
        <Icon className="size-5" />
        {pending ? <PendingDot /> : null}
      </span>
      <span className="w-full truncate">{label}</span>
    </Link>
  );
}

/**
 * Last bottom-bar slot: opens a sheet listing every entry without a tab of its
 * own, under the sidebar's group headers. The tab itself lights up whenever
 * the current route falls under one of `bases`.
 */
function MoreTab({ groups, bases }: { groups: NavGroup[]; bases: readonly string[] }) {
  const [open, setOpen] = useState(false);
  const { pathname } = useLocation();
  const active = bases.some((base) => covers(pathname, base));

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className={cn(
          "flex min-h-[56px] flex-1 flex-col items-center justify-center gap-1 px-1 text-center text-[11px] font-semibold",
          active ? "text-mint-600" : "text-ink-500",
        )}
      >
        <EllipsisIcon className="size-5" />
        <span className="w-full truncate">Thêm</span>
      </button>
      <HvModal open={open} onOpenChange={setOpen} title="Thêm">
        <div className="flex flex-col gap-1">
          {groups.map((group) => (
            <NavSection
              key={group.header ?? "top"}
              group={group}
              onNavigate={() => setOpen(false)}
            />
          ))}
        </div>
      </HvModal>
    </>
  );
}

function centerInitial(name: string) {
  return shortCenterName(name).charAt(0);
}

/**
 * Prototype tenant card under the logo: center initial disc, center name,
 * and the caller's role — derived through `useCenterContext`, the one owner
 * of the role-shaped `/centers/me` narrowing. While the query resolves (or
 * after it fails) the card keeps its box with placeholder text so the nav
 * below never shifts.
 */
function CenterCard() {
  const { centerName: name, isOwner } = useCenterContext();
  return (
    <div className="mx-4 mb-2 flex items-center gap-2.5 rounded-2xl border-[1.5px] border-line-200 bg-cream-100 px-2.5 py-2">
      <span
        aria-hidden
        className="flex size-[34px] shrink-0 items-center justify-center rounded-[10px] bg-mint-400 font-display text-[15px] font-extrabold text-on-brand"
      >
        {name ? centerInitial(name) : ""}
      </span>
      <span className="min-w-0 flex-1">
        <span className="block truncate text-[13.5px] font-extrabold text-ink-900">
          {name ?? "Đang tải…"}
        </span>
        <span className="block text-[11.5px] text-ink-500">
          {name ? memberRoleLabel(isOwner) : " "}
        </span>
      </span>
    </div>
  );
}

/** Authenticated app shell: full sidebar at lg+, icon rail at md–lg, bottom tab bar under md. */
export function DashboardLayout() {
  const { groups, overflowBases } = useNav();
  const entries = groups.flatMap((group) => group.entries);
  const primaryTabs = entries.filter((entry) => entry.primaryTab);
  const overflowGroups = filterEntries(groups, (entry) => !entry.primaryTab);
  const navPaths = entries.map((entry) => entry.to).filter((to): to is string => to !== null);
  const crumb = useCrumb(groups, navPaths);

  return (
    <NavPathsContext.Provider value={navPaths}>
      <div className="flex min-h-svh bg-cream-100">
        {/* Both side navs are pinned to the viewport (sticky + h-svh) rather
          than stretched by the flex row, so a long page never scrolls the
          nav away with it; the window stays the only page scroller and the
          nav scrolls inside its own min-h-0 region. */}
        <aside className="hidden lg:sticky lg:top-0 lg:flex lg:h-svh lg:w-[236px] lg:shrink-0 lg:flex-col lg:border-r lg:border-line-200 lg:bg-white">
          <div className="flex items-center gap-3 p-6 pb-4">
            <img src="/favicon.svg" alt="" aria-hidden="true" className="h-10 w-10 shrink-0" />
            <div>
              <p className="font-display text-[22px] font-extrabold text-ink-900">Teka</p>
              <p className="text-[12px] text-ink-500">Quản lý lớp học</p>
            </div>
          </div>
          <CenterCard />
          {/* min-h-0 + overflow so short viewports scroll the nav instead of
            clipping its last entries. */}
          <nav aria-label="Main" className="flex min-h-0 flex-1 flex-col overflow-y-auto px-4 pb-4">
            {groups.map((group) => (
              <NavSection key={group.header ?? "top"} group={group} dense />
            ))}
          </nav>
        </aside>

        <aside className="hidden md:sticky md:top-0 md:flex md:h-svh md:w-[72px] md:shrink-0 md:flex-col md:items-center md:border-r md:border-line-200 md:bg-white lg:hidden">
          <img src="/favicon.svg" alt="Teka" className="mt-6 h-9 w-9 shrink-0" />
          <nav
            aria-label="Main"
            className="flex min-h-0 flex-1 flex-col items-center gap-4 overflow-y-auto pb-6 pt-4"
          >
            {groups.map((group) => (
              <div
                key={group.header ?? "top"}
                role={group.header ? "group" : undefined}
                aria-label={group.header ?? undefined}
                className="flex flex-col items-center gap-2"
              >
                {group.entries.map((entry) => (
                  <RailNavItem key={entry.label} {...entry} />
                ))}
              </div>
            ))}
          </nav>
        </aside>

        <div className="flex min-w-0 flex-1 flex-col">
          <DashboardTopbar crumb={crumb} />
          <main
            id="main-content"
            className={cn(
              "flex-1 p-4 pb-24",
              "md:mx-auto md:w-full md:max-w-[var(--w-content)] md:p-6 md:pb-6",
              "lg:max-w-[var(--w-page)] lg:px-8 lg:py-7",
            )}
          >
            <Outlet />
          </main>
        </div>

        <nav
          aria-label="Main"
          className="fixed inset-x-0 bottom-0 z-40 flex border-t border-line-200 bg-white md:hidden"
        >
          {primaryTabs.map((entry) => (
            <BottomTabItem key={entry.label} {...entry} />
          ))}
          <MoreTab groups={overflowGroups} bases={overflowBases} />
        </nav>
      </div>
    </NavPathsContext.Provider>
  );
}
