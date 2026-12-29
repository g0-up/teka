import { Navigate } from "react-router";

import { HvPageHeader, HvStateBlock } from "@/components/hv";
import { CenterGroupNoticeSection } from "@/features/group-notice";

import { TransferInfoSection } from "../components/transfer-info-section";
import { useCenter } from "../hooks/use-center";
import { useCenterContext } from "../hooks/use-center-context";

/**
 * Owner-only "Cấu hình học phí": the account printed on tuition notices, the
 * Zalo group templates and the monthly due day. The content stays a child of
 * the guard so its queries never mount for anyone else.
 */
export function BillingSettingsPage() {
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
        title="Cấu hình học phí"
        description="Tài khoản nhận chuyển khoản và mẫu thông báo học phí dùng chung cho cả trung tâm."
      />
      <div className="mt-[18px]">
        <BillingSettingsContent />
      </div>
    </div>
  );
}

function BillingSettingsContent() {
  const { data, isPending, isError, refetch } = useCenter();

  if (isPending) {
    return <HvStateBlock state="loading" title="Đang tải cấu hình học phí…" />;
  }
  if (isError || !("members" in data)) {
    return (
      <HvStateBlock
        state="error"
        title="Không tải được cấu hình học phí"
        description="Kiểm tra kết nối rồi thử lại."
        onRetry={() => void refetch()}
      />
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <TransferInfoSection
        account={data.center.transfer_account}
        updatedAt={data.center.transfer_info_updated_at}
      />
      <CenterGroupNoticeSection />
    </div>
  );
}
