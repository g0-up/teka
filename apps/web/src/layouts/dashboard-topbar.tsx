import {
  CalendarIcon,
  ChevronDownIcon,
  LoaderCircleIcon,
  LogOutIcon,
  UserIcon,
} from "lucide-react";
import { DropdownMenu } from "radix-ui";
import type { ReactNode } from "react";
import { Link, useLocation } from "react-router";

import { useAuthStore, useLogout } from "@/features/auth";
import { useCurrentPeriod } from "@/features/billing";
import { useCenterContext } from "@/features/center";
import { cn, formatPhoneLocal, nameInitial } from "@/lib/utils";

import { memberRoleLabel, shortCenterName } from "./center-labels";

/** Where the current route sits in the nav: its group header and entry label. */
export interface Crumb {
  /** Null for ungrouped entries (Tổng quan), which show the label alone. */
  group: string | null;
  label: string;
}

function Breadcrumb({ crumb }: { crumb: Crumb | null }) {
  if (!crumb) {
    return null;
  }
  return (
    <nav
      aria-label="Vị trí hiện tại"
      className="hidden min-w-0 items-center gap-2 text-[13px] text-ink-500 md:flex"
    >
      {crumb.group ? (
        <>
          <span className="shrink-0">{crumb.group}</span>
          <span aria-hidden className="text-ink-300">
            /
          </span>
        </>
      ) : null}
      <span
        aria-current="page"
        className="truncate font-display text-[15px] font-bold text-ink-900"
      >
        {crumb.label}
      </span>
    </nav>
  );
}

/**
 * The current billing period, compact enough for the top bar: "T12" on
 * phones, "Tháng 12/2026" from md, plus the open/closed status from lg. It
 * links into Chốt sổ only for billing.read holders — the same gate as that
 * nav entry — and is a plain label otherwise. It renders nothing, divider
 * included, until the period resolves; resolving needs billing.create (the
 * lookup creates the period on first visit), so a role without it never
 * gets the chip.
 */
function CurrentPeriodChip() {
  const { has, isResolved } = useCenterContext();
  const { data: period } = useCurrentPeriod();
  if (!period) {
    return null;
  }
  const monthYear = `${period.month}/${period.year}`;
  const isOpen = period.status === "open";
  const status = isOpen ? "Đang mở" : "Đã chốt";
  const label = (
    <>
      <span className="sr-only">{`Kỳ hiện tại: tháng ${monthYear}, ${status.toLowerCase()}`}</span>
      <CalendarIcon aria-hidden className="size-4 shrink-0" />
      <span aria-hidden className="md:hidden">
        T{period.month}
      </span>
      <span aria-hidden className="hidden md:inline">
        Tháng {monthYear}
      </span>
      <span
        aria-hidden
        className={cn(
          "hidden items-center gap-1.5 font-bold text-ink-500 before:size-[7px] before:rounded-full before:content-[''] lg:inline-flex",
          isOpen ? "before:bg-mint-400" : "before:bg-ink-300",
        )}
      >
        {status}
      </span>
    </>
  );
  const chipClassName =
    "inline-flex min-h-11 shrink-0 items-center gap-2 whitespace-nowrap rounded-full bg-mint-50 px-3.5 text-[13px] font-extrabold text-mint-600";

  const chip =
    isResolved && has("billing.read") ? (
      <Link
        to={`/billing/${period.id}`}
        title={`Mở Chốt sổ tháng ${monthYear}`}
        className={cn(
          chipClassName,
          "transition-colors duration-(--dur-fast) hover:bg-mint-100 hover:text-mint-700 focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-mint-200",
        )}
      >
        {label}
      </Link>
    ) : (
      <span className={chipClassName}>{label}</span>
    );
  return (
    <>
      {chip}
      <span aria-hidden className="mx-1 h-7 w-px shrink-0 bg-line-200" />
    </>
  );
}

const menuItemClassName =
  "flex min-h-11 w-full cursor-pointer select-none items-center gap-3 rounded-[var(--radius-sm)] px-3 text-left text-[14px] font-extrabold outline-none transition-colors duration-(--dur-fast) data-disabled:cursor-progress";

function MenuItemIcon({ children }: { children: ReactNode }) {
  return (
    <span className="inline-flex size-[18px] shrink-0 items-center justify-center">{children}</span>
  );
}

/**
 * Account menu (WAI-ARIA menu button via Radix): avatar trigger, a header
 * naming who is signed in and where, then Hồ sơ giáo viên and Đăng xuất.
 * Logging out keeps the menu open on a disabled, spinning item until the
 * session clears — the protected route then leaves for /login, so a slow
 * revoke never looks like a dead click.
 */
function UserMenu() {
  const user = useAuthStore((state) => state.user);
  const { centerName, isOwner, isResolved } = useCenterContext();
  const logout = useLogout();
  const { pathname } = useLocation();
  const onProfile = pathname === "/profile" || pathname.startsWith("/profile/");

  const fullName = user?.full_name ?? "";
  const initial = nameInitial(fullName);
  const role = isResolved ? memberRoleLabel(isOwner) : null;

  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger
        aria-label={`Tài khoản: ${fullName}`}
        className={cn(
          "group flex min-h-11 shrink-0 items-center gap-2.5 rounded-full border-[1.5px] border-transparent p-1 lg:py-1 lg:pl-1 lg:pr-3",
          "transition-colors duration-(--dur-fast) hover:bg-cream-100",
          "data-[state=open]:border-mint-200 data-[state=open]:bg-mint-50",
          "focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-mint-200",
        )}
      >
        <span
          aria-hidden
          className="flex size-9 shrink-0 items-center justify-center rounded-full bg-mint-100 font-display text-[16px] font-extrabold text-mint-700"
        >
          {initial}
        </span>
        <span aria-hidden className="hidden text-left leading-tight lg:block">
          <span className="block max-w-40 truncate text-[13.5px] font-extrabold text-ink-900">
            {fullName}
          </span>
          {role ? <span className="block text-[12px] text-ink-500">{role}</span> : null}
        </span>
        <ChevronDownIcon
          aria-hidden
          className="hidden size-4 text-ink-400 transition-transform duration-(--dur-fast) group-data-[state=open]:rotate-180 lg:block"
        />
      </DropdownMenu.Trigger>

      <DropdownMenu.Portal>
        <DropdownMenu.Content
          align="end"
          sideOffset={8}
          className={cn(
            "z-50 w-72 max-w-[calc(100vw-32px)] rounded-[var(--radius-lg)] border border-line-200 bg-white p-2 shadow-soft-lg outline-none",
            "origin-(--radix-dropdown-menu-content-transform-origin) duration-150",
            "data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95",
            "data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95",
            "motion-reduce:animate-none",
          )}
        >
          <DropdownMenu.Label className="flex items-center gap-3 p-3">
            <span
              aria-hidden
              className="flex size-11 shrink-0 items-center justify-center rounded-full bg-mint-100 font-display text-[19px] font-extrabold text-mint-700"
            >
              {initial}
            </span>
            <span className="min-w-0">
              <span className="block truncate text-[15px] font-extrabold text-ink-900">
                {fullName}
              </span>
              {user?.phone ? (
                <span className="mt-0.5 block text-[12px] text-ink-500">
                  {formatPhoneLocal(user.phone)}
                </span>
              ) : null}
              {role ? (
                <span className="mt-1.5 inline-block max-w-full truncate rounded-full bg-cream-200 px-2 py-0.5 text-[11.5px] font-extrabold text-ink-700">
                  {centerName ? `${role} · ${shortCenterName(centerName)}` : role}
                </span>
              ) : null}
            </span>
          </DropdownMenu.Label>
          <DropdownMenu.Separator className="mx-2 my-1 h-px bg-line-200" />
          <DropdownMenu.Item asChild>
            <Link
              to="/profile"
              aria-current={onProfile ? "page" : undefined}
              className={cn(
                menuItemClassName,
                onProfile
                  ? "bg-mint-50 text-mint-600 data-highlighted:bg-mint-100 data-highlighted:text-mint-700"
                  : "text-ink-700 data-highlighted:bg-cream-100",
              )}
            >
              <MenuItemIcon>
                <UserIcon aria-hidden className={cn("size-[18px]", !onProfile && "text-ink-500")} />
              </MenuItemIcon>
              Hồ sơ giáo viên
            </Link>
          </DropdownMenu.Item>
          <DropdownMenu.Separator className="mx-2 my-1 h-px bg-line-200" />
          <DropdownMenu.Item
            disabled={logout.isPending}
            onSelect={(event) => {
              event.preventDefault();
              logout.mutate();
            }}
            className={cn(menuItemClassName, "text-coral-600 data-highlighted:bg-coral-100")}
          >
            <MenuItemIcon>
              {logout.isPending ? (
                <LoaderCircleIcon
                  aria-hidden
                  className="size-4 animate-spin motion-reduce:animate-none"
                />
              ) : (
                <LogOutIcon aria-hidden className="size-[18px]" />
              )}
            </MenuItemIcon>
            {logout.isPending ? "Đang đăng xuất…" : "Đăng xuất"}
          </DropdownMenu.Item>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );
}

/**
 * Sticky top bar over the content column at every width: the brand on
 * phones (the side navs carry it from md), the current location from md,
 * then the current period and the account menu — the one home for profile
 * and logout now that the sidebar and rail no longer carry them.
 */
export function DashboardTopbar({ crumb }: { crumb: Crumb | null }) {
  return (
    <header
      data-app-topbar
      className="sticky top-0 z-30 flex h-(--h-topbar) shrink-0 items-center gap-3 border-b border-line-200 bg-white/92 px-4 backdrop-blur-sm backdrop-saturate-150 md:px-6 lg:px-8"
    >
      <Link
        to="/"
        aria-label="Teka — Tổng quan"
        className="flex min-h-11 items-center gap-2 rounded-[var(--radius-sm)] md:hidden"
      >
        <img src="/favicon.svg" alt="" className="size-8" />
        <span className="font-display text-[20px] font-extrabold text-ink-900">Teka</span>
      </Link>
      <Breadcrumb crumb={crumb} />
      <div className="ml-auto flex items-center gap-2">
        <CurrentPeriodChip />
        <UserMenu />
      </div>
    </header>
  );
}
