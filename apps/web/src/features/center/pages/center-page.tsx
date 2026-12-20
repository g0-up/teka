import { ChevronRightIcon, PencilIcon } from "lucide-react";
import { useState, type ReactNode } from "react";
import { Link } from "react-router";

import { HvBadge, HvButton, HvCard, HvPageHeader, HvStateBlock } from "@/components/hv";
import { CenterGroupNoticeSection } from "@/features/group-notice";
import { InviteSection } from "@/features/invitation";

import { BillingCatalogSection } from "../components/billing-catalog-section";
import { MemberList } from "../components/member-list";
import { MemberPermissionsDialog } from "../components/member-permissions-dialog";
import { RemoveMemberDialog } from "../components/remove-member-dialog";
import { RenameCenterDialog } from "../components/rename-center-dialog";
import { TransferInfoSection } from "../components/transfer-info-section";
import { useCenter } from "../hooks/use-center";
import type { CenterMember } from "../schemas/center-schemas";

/** One header above every state of the page, loading and error included. */
function CenterPageLayout({ children }: { children: ReactNode }) {
  return (
    <div>
      <HvPageHeader
        title="Trung tâm"
        description="Giáo viên trong cùng trung tâm chia sẻ dữ liệu lớp học và học phí."
      />
      <div className="mt-[18px]">{children}</div>
    </div>
  );
}

/**
 * "Trung tâm" settings page. `GET /centers/me` is role-shaped: an owner gets
 * the full center plus roster and can rename, invite, disable members, and
 * keep the billing catalogs; a non-owner member gets only the center's name
 * (and never fetches the catalogs) — accounts join exclusively through an
 * owner-issued invite, so there is no join or self-leave path.
 */
export function CenterPage() {
  const { data, isPending, isError, refetch } = useCenter();
  const [renameOpen, setRenameOpen] = useState(false);
  const [removeTarget, setRemoveTarget] = useState<CenterMember | null>(null);
  const [permissionsTarget, setPermissionsTarget] = useState<CenterMember | null>(null);

  if (isPending) {
    return (
      <CenterPageLayout>
        <HvStateBlock state="loading" title="Đang tải thông tin trung tâm…" />
      </CenterPageLayout>
    );
  }
  if (isError || !data) {
    return (
      <CenterPageLayout>
        <HvStateBlock
          state="error"
          title="Không tải được thông tin trung tâm"
          description="Kiểm tra kết nối rồi thử lại."
          onRetry={() => void refetch()}
        />
      </CenterPageLayout>
    );
  }

  if (!("members" in data)) {
    return (
      <CenterPageLayout>
        <HvCard>
          <p className="truncate font-display text-[length:var(--text-md)] font-bold text-ink-900">
            {data.center_name}
          </p>
          <HvBadge variant="neutral" size="sm" className="mt-1.5">
            Thành viên
          </HvBadge>
        </HvCard>
      </CenterPageLayout>
    );
  }

  const { center, members } = data;

  return (
    <CenterPageLayout>
      <div className="flex flex-col gap-4">
        <HvCard>
          <div className="flex items-center gap-3">
            <div className="min-w-0 flex-1">
              <p className="truncate font-display text-[length:var(--text-md)] font-bold text-ink-900">
                {center.name}
              </p>
              <HvBadge variant="success" size="sm" className="mt-1.5">
                Chủ trung tâm
              </HvBadge>
            </div>
            <HvButton
              type="button"
              variant="ghost"
              size="sm"
              aria-label="Đổi tên trung tâm"
              onClick={() => setRenameOpen(true)}
            >
              <PencilIcon aria-hidden className="size-4" />
              Đổi tên
            </HvButton>
          </div>
        </HvCard>

        <HvCard>
          <p className="font-display text-[length:var(--text-md)] font-bold text-ink-900">
            Giáo viên trong trung tâm
          </p>
          <MemberList
            members={members}
            canRemove
            onRemove={(member) => setRemoveTarget(member)}
            onManagePermissions={(member) => setPermissionsTarget(member)}
          />
        </HvCard>

        <HvCard interactive className="p-0">
          <Link
            to="/center/permissions"
            aria-label="Phân quyền vai trò"
            className="flex items-center gap-3 rounded-[inherit] p-[var(--pad-card)] focus-visible:outline-none focus-visible:ring-4"
          >
            <div className="min-w-0 flex-1">
              <p className="font-display text-[length:var(--text-md)] font-bold text-ink-900">
                Phân quyền vai trò
              </p>
              <p className="mt-1 text-[length:var(--text-xs)] text-ink-500">
                Quyền của mỗi vai trò áp dụng cho mọi thành viên giữ vai trò đó. Cấp hoặc chặn riêng
                từng người bằng nút "Phân quyền" ở danh sách giáo viên.
              </p>
            </div>
            <ChevronRightIcon aria-hidden className="size-5 shrink-0 text-ink-400" />
          </Link>
        </HvCard>

        <TransferInfoSection
          account={center.transfer_account}
          updatedAt={center.transfer_info_updated_at}
        />

        <BillingCatalogSection />

        <CenterGroupNoticeSection />

        <InviteSection />
      </div>

      <RenameCenterDialog
        open={renameOpen}
        onOpenChange={setRenameOpen}
        currentName={center.name}
      />
      {removeTarget ? (
        <RemoveMemberDialog
          open
          onOpenChange={(open) => {
            if (!open) {
              setRemoveTarget(null);
            }
          }}
          member={removeTarget}
        />
      ) : null}
      {permissionsTarget ? (
        <MemberPermissionsDialog
          open
          onOpenChange={(open) => {
            if (!open) {
              setPermissionsTarget(null);
            }
          }}
          teacherId={permissionsTarget.id}
        />
      ) : null}
    </CenterPageLayout>
  );
}
