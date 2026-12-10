import { Navigate } from "react-router";

import { HvButton, HvStateBlock } from "@/components/hv";

import { useCurrentPeriod } from "../hooks/use-billing";

/**
 * `billing` (no period id) redirects to `/billing/:currentPeriodId` once the
 * current period resolves — `useCurrentPeriod` is the idempotent
 * create-or-get for today's calendar month, so this always lands somewhere.
 */
export function BillingIndexRedirect() {
  const { data: period, isPending, isError, refetch } = useCurrentPeriod();

  if (isPending) {
    return <HvStateBlock state="loading" title="Đang tải kỳ thu học phí…" />;
  }

  if (isError || !period) {
    return (
      <HvStateBlock
        state="error"
        title="Không tải được kỳ thu học phí hiện tại"
        description="Kiểm tra kết nối rồi thử lại."
        action={
          <HvButton type="button" size="sm" variant="ghost" onClick={() => void refetch()}>
            Thử lại
          </HvButton>
        }
      />
    );
  }

  return <Navigate to={`/billing/${period.id}`} replace />;
}
