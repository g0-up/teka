import * as React from "react";
import { ArrowLeftIcon } from "lucide-react";
import { Link, useLocation, type To } from "react-router";

import { cn } from "@/lib/utils";

import { hvButtonVariants } from "./hv-button-variants";

export type HvPageHeaderLevel = "page" | "detail";

export interface HvPageHeaderBack {
  /**
   * Fallback destination, used when the page was not opened with a
   * `state.from` path. Omit it when the user may not open the parent page:
   * the link then renders only for a `state.from` path.
   */
  to?: To;
  /** Visible text and accessible name, e.g. "Quay lại danh sách khoá học". */
  label: string;
}

export interface HvPageHeaderProps {
  title: React.ReactNode;
  /** "page" = 26px for top-level routes, "detail" = 22px for a record page. */
  level?: HvPageHeaderLevel;
  description?: React.ReactNode;
  /**
   * Back link rendered above the title. It returns to `location.state.from`
   * when the opening link passed an in-app path there (keeps list filters),
   * otherwise to `back.to`.
   */
  back?: HvPageHeaderBack;
  /** Right-aligned slot; wraps below the title on narrow screens. */
  actions?: React.ReactNode;
  /** Badges or status pills inline after the title. */
  meta?: React.ReactNode;
  className?: string;
}

// The fallbacks keep the agreed sizes until the typography tokens declare them.
const titleSizeClassName: Record<HvPageHeaderLevel, string> = {
  page: "text-[length:var(--text-h1-page,26px)]",
  detail: "text-[length:var(--text-h1-detail,22px)]",
};

/**
 * Reads `state.from` written by the link that opened this page. Only a
 * same-origin path is accepted: it must start with a single "/" and contain
 * no backslash or control character, since browsers treat "//host", "/\host"
 * and "/\t/host" as links to another origin.
 */
function internalFromPath(state: unknown): string | null {
  if (typeof state !== "object" || state === null || !("from" in state)) return null;
  const { from } = state;
  if (typeof from !== "string" || !from.startsWith("/")) return null;
  if (from[1] === "/" || from[1] === "\\") return null;
  for (const char of from) {
    const code = char.charCodeAt(0);
    if (char === "\\" || code < 0x20 || code === 0x7f) return null;
  }
  return from;
}

/**
 * The page's single `h1`, with an optional back link, inline meta, subtitle
 * and an actions slot. Every signed-in page renders its title through this
 * so headings share one type scale per page level.
 */
export function HvPageHeader({
  title,
  level = "page",
  description,
  back,
  actions,
  meta,
  className,
}: HvPageHeaderProps) {
  const location = useLocation();
  const backTo = back ? (internalFromPath(location.state) ?? back.to) : undefined;

  return (
    <div className={cn("flex flex-col gap-3", className)}>
      {back && backTo !== undefined ? (
        <Link
          to={backTo}
          className={cn(hvButtonVariants({ variant: "ghost", size: "sm" }), "self-start")}
        >
          <ArrowLeftIcon aria-hidden="true" className="size-4" />
          {back.label}
        </Link>
      ) : null}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 grow">
          <div className="flex flex-wrap items-center gap-2">
            <h1
              className={cn(
                "min-w-0 break-words font-display font-extrabold text-ink-900",
                titleSizeClassName[level],
              )}
            >
              {title}
            </h1>
            {meta}
          </div>
          {description != null ? (
            <div className="mt-1 text-[length:var(--text-body-sm,14px)] text-ink-500">
              {description}
            </div>
          ) : null}
        </div>
        {actions != null ? (
          <div className="flex flex-wrap items-center gap-2">{actions}</div>
        ) : null}
      </div>
    </div>
  );
}
