import { Navigate, useLocation, useParams } from "react-router";

/**
 * `/collections/:periodId` was the per-month page. Bookmarks and in-app links
 * to it land on the same month in period mode of `/collections`: the old
 * `view=contact|class` becomes `group=`, `status` and `class_id` carry over.
 */
function buildPeriodRedirect(periodId: string, search: string): string {
  const old = new URLSearchParams(search);
  const next = new URLSearchParams({ view: "all", period_id: periodId });
  const group = old.get("view");
  if (group === "contact" || group === "class") next.set("group", group);
  for (const key of ["status", "class_id"] as const) {
    const value = old.get(key);
    if (value) next.set(key, value);
  }
  return `/collections?${next.toString()}`;
}

export function PeriodRedirect() {
  const { periodId } = useParams<{ periodId: string }>();
  const { search } = useLocation();
  if (!periodId) return <Navigate to="/collections" replace />;
  return <Navigate to={buildPeriodRedirect(periodId, search)} replace />;
}
