import { useState } from "react";
import { Link } from "react-router";

import {
  HvButton,
  HvCard,
  HvConfirmDialog,
  HvNotice,
  HvStateBlock,
  hvToast,
} from "@/components/hv";
import { useZaloStatus } from "@/features/zalo";
import { apiErrorMessage } from "@/lib/api/errors";
import { formatDateTime } from "@/lib/utils";

import { useClassZaloGroup, useUnbindClassZaloGroup } from "../hooks/use-class-zalo-group";
import { NO_GROUP, PROFILE_ZALO_PATH } from "../lib/group-notice-copy";
import type { ClassZaloGroup } from "../schemas/group-notice-schemas";

import { GroupPickerDialog } from "./group-picker-dialog";

interface ClassZaloGroupCardProps {
  classId: string;
  /** Only the center owner binds a group; everyone else reads its name. */
  isOwner: boolean;
}

/**
 * "Nhóm Zalo của lớp": the group tuition notices are posted to. Anyone who can
 * open the class sees its name; the owner picks, changes or unbinds it.
 */
export function ClassZaloGroupCard({ classId, isOwner }: ClassZaloGroupCardProps) {
  const group = useClassZaloGroup(classId);

  return (
    <HvCard as="section" aria-label="Nhóm Zalo của lớp">
      <h2 className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
        Nhóm Zalo của lớp
      </h2>
      <div className="mt-3 flex flex-col gap-3">
        {group.isPending ? (
          <HvStateBlock state="loading" compact title="Đang tải nhóm Zalo…" />
        ) : group.isError ? (
          <HvStateBlock
            state="error"
            compact
            title="Không tải được nhóm Zalo"
            onRetry={() => void group.refetch()}
          />
        ) : (
          <>
            <div>
              <p
                className={
                  group.data.group_name
                    ? "break-words font-bold text-ink-900"
                    : "text-[length:var(--text-sm)] text-ink-500"
                }
              >
                {group.data.group_name ?? NO_GROUP}
              </p>
              {group.data.picked_at ? (
                <p className="mt-0.5 text-[length:var(--text-xs)] text-ink-500">
                  Gắn lúc {formatDateTime(group.data.picked_at)}
                </p>
              ) : null}
            </div>
            {isOwner ? <OwnerControls classId={classId} group={group.data} /> : null}
          </>
        )}
      </div>
    </HvCard>
  );
}

function OwnerControls({ classId, group }: { classId: string; group: ClassZaloGroup }) {
  const zalo = useZaloStatus();
  const unbind = useUnbindClassZaloGroup(classId);
  const [picking, setPicking] = useState(false);
  const [confirmUnbind, setConfirmUnbind] = useState(false);
  const bound = group.group_name !== null;
  const linkExpired = zalo.data?.status === "expired";
  const needsLink = group.state === "not_linked" || zalo.data?.linked === false || linkExpired;

  function handleUnbind() {
    unbind.mutate(undefined, {
      onSuccess: () => hvToast("Đã bỏ gắn nhóm Zalo", { variant: "success" }),
      onError: (error) =>
        hvToast(apiErrorMessage(error, "Không bỏ gắn được nhóm. Thử lại sau."), {
          variant: "danger",
        }),
      onSettled: () => setConfirmUnbind(false),
    });
  }

  return (
    <>
      {bound && group.state === "account_changed" ? (
        <HvNotice tone="warning" title="Tài khoản Zalo đã đổi">
          Tài khoản Zalo đang liên kết không phải tài khoản đã chọn nhóm này. Không gửi được thông
          báo vào nhóm cho tới khi bạn chọn lại nhóm.
        </HvNotice>
      ) : null}
      {needsLink ? (
        <HvNotice tone="info">
          {linkExpired ? "Liên kết Zalo đã hết hạn. " : "Bạn chưa liên kết tài khoản Zalo. "}
          <Link to={PROFILE_ZALO_PATH} className="font-bold underline">
            {linkExpired ? "Quét lại mã" : "Kết nối Zalo"}
          </Link>{" "}
          để chọn nhóm cho lớp.
        </HvNotice>
      ) : null}
      <div className="flex flex-wrap gap-2">
        {needsLink ? null : (
          <HvButton
            type="button"
            size="sm"
            variant={bound ? "secondary" : "primary"}
            disabled={unbind.isPending}
            onClick={() => setPicking(true)}
          >
            {bound ? "Đổi nhóm" : "Chọn nhóm"}
          </HvButton>
        )}
        {bound ? (
          <HvButton
            type="button"
            size="sm"
            variant="ghost"
            disabled={unbind.isPending}
            onClick={() => setConfirmUnbind(true)}
          >
            Bỏ gắn
          </HvButton>
        ) : null}
      </div>
      {needsLink ? null : (
        <GroupPickerDialog classId={classId} open={picking} onOpenChange={setPicking} />
      )}
      <HvConfirmDialog
        open={confirmUnbind}
        onOpenChange={setConfirmUnbind}
        title="Bỏ gắn nhóm Zalo?"
        description="Lớp sẽ không gửi được thông báo học phí vào nhóm cho tới khi bạn chọn nhóm mới. Nhóm trên Zalo không bị ảnh hưởng."
        confirmLabel="Bỏ gắn"
        tone="danger"
        pending={unbind.isPending}
        onConfirm={handleUnbind}
      />
    </>
  );
}
