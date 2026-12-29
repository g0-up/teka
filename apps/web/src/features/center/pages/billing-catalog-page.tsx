import { Navigate } from "react-router";

import { HvPageHeader } from "@/components/hv";

import { BillingCatalogSection } from "../components/billing-catalog-section";
import { useCenterContext } from "../hooks/use-center-context";

/**
 * Owner-only "Danh mục thu": the other charges and refund reasons the whole
 * center picks from. The section stays a child of the guard so its query never
 * mounts for anyone else.
 */
export function BillingCatalogPage() {
  const { isOwner, isResolved, isError } = useCenterContext();

  if (!isResolved && !isError) {
    return null;
  }
  if (!isOwner) {
    return <Navigate to="/" replace />;
  }

  return (
    <div>
      <HvPageHeader
        title="Danh mục thu"
        description="Danh sách dùng chung cho cả trung tâm khi lập hoá đơn đợt và khi hoàn tiền."
      />
      <div className="mt-[18px]">
        <BillingCatalogSection />
      </div>
    </div>
  );
}
