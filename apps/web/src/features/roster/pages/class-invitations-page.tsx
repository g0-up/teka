import { useState } from "react";
import { Link } from "react-router";

import {
  HvBadge,
  HvButton,
  HvCard,
  HvChip,
  HvConfirmDialog,
  HvPageHeader,
  HvStateBlock,
  hvTableClasses,
  HvTableScroll,
  hvToast,
} from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { apiErrorMessage } from "@/lib/api/errors";
import { cn } from "@/lib/utils";
import { formatDateTime } from "@/lib/utils/format";

import { ConfirmInvitationDialog } from "../components/confirm-invitation-dialog";
import {
  useAcceptClassInvitation,
  useCancelClassInvitation,
  useClassInvitations,
  useDeclineClassInvitation,
  useRemindClassInvitation,
} from "../hooks/use-class-invitations";
import {
  invitationInView,
  invitationStatusLabel,
  invitationStatusVariant,
  invitationViewLabel,
  invitationViews,
  type InvitationView,
} from "../lib/class-invitation-labels";
import type { ClassInvitation } from "../schemas/roster-schemas";

const headCell = hvTableClasses.headCell({ density: "compact" });
const bodyCell = hvTableClasses.cell({ density: "compact" });

/**
 * `/class-invitations` — one list for both roles. The API already narrows a
 * member to their own invitations and hands the owner every row, so the page
 * fetches once and filters by status client-side; the chips carry counts
 * from that single fetch. Member rows answer (accept/decline); owner rows
 * remind, cancel and confirm — confirm is what writes the stint.
 */
export function ClassInvitationsPage() {
  const { isOwner } = useCenterContext();
  const [view, setView] = useState<InvitationView>("all");
  const [cancelling, setCancelling] = useState<ClassInvitation | null>(null);
  const [confirming, setConfirming] = useState<ClassInvitation | null>(null);
  const list = useClassInvitations();
  const accept = useAcceptClassInvitation();
  const decline = useDeclineClassInvitation();
  const remind = useRemindClassInvitation();
  const cancel = useCancelClassInvitation();

  const all = list.data ?? [];
  const rows = all.filter((item) => invitationInView(item.status, view));
  const busyId = [accept, decline, remind].find((m) => m.isPending)?.variables ?? null;

  function run(
    mutation: typeof accept,
    invitation: ClassInvitation,
    success: string,
    failure: string,
  ) {
    mutation.mutate(invitation.id, {
      onSuccess: () => hvToast(success),
      onError: (error) => hvToast(apiErrorMessage(error, failure), { variant: "danger" }),
    });
  }

  return (
    <div className="flex flex-col gap-4">
      <HvPageHeader
        title="Lời mời nhận lớp"
        description="Giáo viên được mời vào lớp phải xác nhận trước khi xuất hiện trong Đội ngũ giảng dạy."
      />

      <div role="radiogroup" aria-label="Lọc theo trạng thái" className="flex flex-wrap gap-2">
        {invitationViews.map((item) => (
          <HvChip
            key={item}
            role="radio"
            size="sm"
            pressed={item === view}
            count={
              list.data ? all.filter((row) => invitationInView(row.status, item)).length : undefined
            }
            onClick={() => setView(item)}
          >
            {invitationViewLabel[item]}
          </HvChip>
        ))}
      </div>

      {list.isPending ? (
        <HvStateBlock state="loading" title="Đang tải lời mời" />
      ) : list.isError ? (
        <HvStateBlock
          state="error"
          title="Không tải được lời mời"
          onRetry={() => void list.refetch()}
        />
      ) : rows.length === 0 ? (
        <HvStateBlock state="empty" title="Không có lời mời nào." />
      ) : (
        <HvCard padding="none">
          <HvTableScroll aria-label="Bảng lời mời vào lớp">
            <table className="w-full min-w-[820px] table-fixed border-collapse text-left text-[length:var(--text-xs)]">
              <colgroup>
                <col className="w-[62px]" />
                <col className="w-[30%]" />
                <col className="w-[21%]" />
                <col className="w-[15%]" />
                <col className="w-[15%]" />
                <col className="w-[238px]" />
              </colgroup>
              <thead>
                <tr>
                  <th className={headCell}>STT</th>
                  <th className={headCell}>Lớp học</th>
                  <th className={headCell}>Giáo viên</th>
                  <th className={headCell}>Gửi lúc</th>
                  <th className={headCell}>Trạng thái</th>
                  <th className={headCell}>
                    <span className="sr-only">Thao tác</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.map((item, index) => {
                  const busy = busyId === item.id;
                  const open = item.status === "pending" || item.status === "accepted";
                  return (
                    <tr key={item.id} className="transition-colors hover:bg-cream-100">
                      <td className={cn(bodyCell, "font-extrabold text-ink-500")}>{index + 1}</td>
                      <td className={bodyCell}>
                        {isOwner || item.status === "assigned" ? (
                          <Link
                            to={`/classes/${item.class_id}`}
                            className="font-extrabold text-ink-900 hover:text-sky-500"
                          >
                            {item.class_name}
                          </Link>
                        ) : (
                          // The class detail is own-rows for members: until the
                          // stint exists the invitee has nothing to open there.
                          <span className="font-extrabold text-ink-900">{item.class_name}</span>
                        )}
                        <div className="truncate text-[length:var(--text-2xs)] text-ink-500">
                          {item.course_name ?? "Chưa gắn khóa"}
                        </div>
                        {item.message ? (
                          <div className="mt-0.5 text-[length:var(--text-2xs)] italic text-ink-500">
                            “{item.message}”
                          </div>
                        ) : null}
                      </td>
                      <td className={bodyCell}>
                        <div className="font-bold text-ink-900">{item.teacher_name}</div>
                        <div className="text-[length:var(--text-2xs)] text-ink-500">
                          {item.role_label}
                        </div>
                      </td>
                      <td className={cn(bodyCell, "text-ink-500")}>
                        {formatDateTime(item.sent_at)}
                        {item.reminded_at ? (
                          <span className="block text-[length:var(--text-2xs)] text-ink-500">
                            Nhắc lại {formatDateTime(item.reminded_at)}
                          </span>
                        ) : null}
                      </td>
                      <td className={bodyCell}>
                        <HvBadge variant={invitationStatusVariant[item.status]} size="sm">
                          {invitationStatusLabel[item.status]}
                        </HvBadge>
                      </td>
                      <td className={bodyCell}>
                        <div className="flex flex-wrap justify-end gap-1">
                          {isOwner && open ? (
                            <>
                              <HvButton
                                variant="outline"
                                size="xs"
                                disabled={busy}
                                onClick={() => setConfirming(item)}
                              >
                                {item.role_key === "giao_vien" ? "GV nhận lớp" : "Phân công"}
                              </HvButton>
                              {item.status === "pending" ? (
                                <HvButton
                                  variant="outline"
                                  size="xs"
                                  disabled={busy}
                                  onClick={() =>
                                    run(
                                      remind,
                                      item,
                                      `Đã nhắc lại ${item.teacher_name}`,
                                      "Không nhắc lại được.",
                                    )
                                  }
                                >
                                  Nhắc lại
                                </HvButton>
                              ) : null}
                              <HvButton
                                variant="danger-outline"
                                size="xs"
                                disabled={busy}
                                onClick={() => setCancelling(item)}
                              >
                                Huỷ
                              </HvButton>
                            </>
                          ) : null}
                          {!isOwner && item.status === "pending" ? (
                            <>
                              <HvButton
                                variant="outline"
                                size="xs"
                                disabled={busy}
                                onClick={() =>
                                  run(
                                    accept,
                                    item,
                                    `Đã nhận lời mời lớp ${item.class_name}`,
                                    "Không nhận được lời mời.",
                                  )
                                }
                              >
                                Chấp nhận
                              </HvButton>
                              <HvButton
                                variant="danger-outline"
                                size="xs"
                                disabled={busy}
                                onClick={() =>
                                  run(
                                    decline,
                                    item,
                                    `Đã từ chối lời mời lớp ${item.class_name}`,
                                    "Không từ chối được.",
                                  )
                                }
                              >
                                Từ chối
                              </HvButton>
                            </>
                          ) : null}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </HvTableScroll>
        </HvCard>
      )}

      <HvConfirmDialog
        open={cancelling !== null}
        onOpenChange={(open) => {
          if (!open) setCancelling(null);
        }}
        title={cancelling ? `Huỷ lời mời của ${cancelling.teacher_name}?` : "Huỷ lời mời?"}
        description="Người được mời sẽ không còn thấy lời mời này. Bạn có thể gửi lại sau."
        confirmLabel="Huỷ lời mời"
        cancelLabel="Giữ lại"
        tone="danger"
        pending={cancel.isPending}
        onConfirm={() => {
          if (!cancelling) return;
          cancel.mutate(cancelling.id, {
            onSuccess: () => {
              hvToast(`Đã huỷ lời mời của ${cancelling.teacher_name}`);
              setCancelling(null);
            },
            onError: (error) =>
              hvToast(apiErrorMessage(error, "Không huỷ được lời mời."), { variant: "danger" }),
          });
        }}
      />

      {confirming ? (
        <ConfirmInvitationDialog
          invitation={confirming}
          onOpenChange={(open) => {
            if (!open) setConfirming(null);
          }}
        />
      ) : null}
    </div>
  );
}
