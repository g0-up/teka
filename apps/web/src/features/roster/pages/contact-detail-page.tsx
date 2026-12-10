import { useState, type ReactNode } from "react";
import { Link, Navigate, useParams } from "react-router";

import {
  HvBadge,
  HvButton,
  HvCard,
  HvConfirmDialog,
  HvPageHeader,
  HvStateBlock,
  hvToast,
} from "@/components/hv";
import { useZaloStatus } from "@/features/zalo";
import { useCenterContext } from "@/features/center";
import { ApiError } from "@/lib/api/errors";
import { formatPhoneLocal } from "@/lib/utils";

import { ContactDialog } from "../components/contact-dialog";
import { StudentDialog } from "../components/student-dialog";
import { ZaloFriendPicker } from "../components/zalo-friend-picker";
import { useClearContactZaloMapping, useContact } from "../hooks/use-contacts";
import { useStudentsList } from "../hooks/use-students";
import type { Contact } from "../schemas/roster-schemas";

/**
 * The contact's Zalo mapping: which friend receives this family's fee
 * notifications. Every state that cannot pick a friend (unlinked, expired)
 * routes to the profile page instead of opening the picker, so the friends
 * API — a live call from the teacher's Zalo account — is never hit while it
 * cannot succeed.
 */
function ContactZaloCard({ contact }: { contact: Contact }) {
  const { data: status, isPending, isError, refetch } = useZaloStatus();
  const [pickerOpen, setPickerOpen] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const clearMapping = useClearContactZaloMapping(contact.id);

  let body: ReactNode;
  if (isPending) {
    body = <HvStateBlock state="loading" compact title="Đang tải trạng thái Zalo…" />;
  } else if (isError) {
    // An unreadable status must not be drawn as "not connected": a linked
    // teacher would be sent to the profile page to link a second time.
    body = (
      <HvStateBlock
        state="error"
        compact
        title="Không tải được trạng thái Zalo"
        action={
          <HvButton type="button" variant="ghost" size="sm" onClick={() => void refetch()}>
            Thử lại
          </HvButton>
        }
      />
    );
  } else if (!status?.linked) {
    body = (
      <p className="text-[13px] text-ink-500">
        Chưa kết nối Zalo để gửi thông báo học phí.{" "}
        <Link to="/profile" className="font-bold text-mint-600 underline-offset-4 hover:underline">
          Kết nối Zalo trước
        </Link>
      </p>
    );
  } else if (status.status === "expired") {
    body = (
      <p className="text-[13px] text-ink-500">
        Phiên Zalo đã hết hạn.{" "}
        <Link to="/profile" className="font-bold text-mint-600 underline-offset-4 hover:underline">
          Quét lại mã
        </Link>
      </p>
    );
  } else if (contact.zalo_name) {
    body = (
      <div className="flex flex-wrap items-center justify-between gap-2">
        <HvBadge variant="success" dot>
          {contact.zalo_name}
        </HvBadge>
        <HvButton variant="ghost" size="sm" onClick={() => setConfirmOpen(true)}>
          Bỏ liên kết
        </HvButton>
      </div>
    );
  } else {
    body = (
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-[13px] text-ink-500">Chưa liên kết bạn Zalo nào.</p>
        <HvButton size="sm" onClick={() => setPickerOpen(true)}>
          Chọn bạn Zalo
        </HvButton>
      </div>
    );
  }

  return (
    <HvCard className="flex flex-col gap-2">
      <h2 className="font-display text-[16px] font-bold text-ink-900">Zalo</h2>
      {body}
      {/* Mounted only while open so a closed picker keeps no stale query/mutation state. */}
      {pickerOpen ? (
        <ZaloFriendPicker open={pickerOpen} onOpenChange={setPickerOpen} contactId={contact.id} />
      ) : null}
      <HvConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title="Bỏ liên kết Zalo?"
        description={`Thông báo học phí sẽ không gửi được cho ${contact.full_name} qua Zalo nữa.`}
        confirmLabel={clearMapping.isPending ? "Đang xử lý…" : "Bỏ liên kết"}
        cancelLabel="Huỷ"
        tone="danger"
        pending={clearMapping.isPending}
        onConfirm={() =>
          clearMapping.mutate(undefined, {
            onSuccess: () => setConfirmOpen(false),
            onError: () => hvToast("Không thể bỏ liên kết. Thử lại sau.", { variant: "danger" }),
          })
        }
      />
    </HvCard>
  );
}

/**
 * The mapping without the controls, for a viewer who may not write it: no
 * Zalo status request, just who receives this family's notifications.
 */
function ContactZaloReadOnlyCard({ contact }: { contact: Contact }) {
  return (
    <HvCard className="flex flex-col gap-2">
      <h2 className="font-display text-[16px] font-bold text-ink-900">Zalo</h2>
      {contact.zalo_name ? (
        <HvBadge variant="success" dot className="self-start">
          {contact.zalo_name}
        </HvBadge>
      ) : (
        <p className="text-[13px] text-ink-500">Chưa liên kết bạn Zalo nào.</p>
      )}
    </HvCard>
  );
}

/**
 * The contact page needs contacts.view_all (the owner always holds it). The
 * guard is a shell so the contact queries never mount for anyone else.
 */
export function ContactDetailPage() {
  const { has, isResolved, isError } = useCenterContext();

  if (!isResolved && !isError) {
    return null;
  }
  if (!has("contacts.view_all")) {
    return <Navigate to="/students" replace />;
  }
  return <ContactDetailContent />;
}

/** Contact header (tap-to-call) plus the list of children linked to it. */
function ContactDetailContent() {
  const { id } = useParams<{ id: string }>();
  const { data: contact, isPending, isError, error, refetch } = useContact(id);
  const studentsQuery = useStudentsList({ contact_id: id, per_page: 50 });
  const students = studentsQuery.data?.items ?? [];
  const [editOpen, setEditOpen] = useState(false);
  const [addStudentOpen, setAddStudentOpen] = useState(false);
  // Contact and student records are owner-managed; a reader who is not the
  // owner sees the data without the edit controls. Zalo mapping writes follow
  // reports.send, the same gate the API applies.
  const { isOwner, has } = useCenterContext();
  const canMapZalo = has("reports.send");
  // The contacts tab lives on the student list, which needs students.list on
  // top of the contacts.view_all this page already holds.
  const canOpenContactList = has("students.list");

  if (isPending) {
    return <HvStateBlock state="loading" title="Đang tải người liên hệ…" />;
  }

  // Only a 404 (or an empty success) means the contact is gone; any other
  // failure is a load error the user can retry, not a missing record.
  const notFound = isError ? error instanceof ApiError && error.status === 404 : !contact;
  if (notFound) {
    return <HvStateBlock state="empty" title="Không tìm thấy người liên hệ." />;
  }

  if (isError || !contact) {
    return (
      <HvStateBlock
        state="error"
        title="Không tải được người liên hệ"
        description="Kiểm tra kết nối rồi thử lại."
        action={
          <HvButton type="button" size="sm" variant="ghost" onClick={() => void refetch()}>
            Thử lại
          </HvButton>
        }
      />
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <HvPageHeader
        level="detail"
        back={{
          to: canOpenContactList ? "/students?tab=contacts" : undefined,
          label: "Quay lại trang học sinh",
        }}
        title={contact.full_name}
        description={
          <a
            href={`tel:${contact.phone}`}
            className="inline-block text-[14px] font-bold text-mint-600 underline-offset-4 hover:underline"
          >
            {formatPhoneLocal(contact.phone)}
          </a>
        }
        actions={
          isOwner ? (
            <HvButton variant="ghost" size="sm" onClick={() => setEditOpen(true)}>
              Sửa
            </HvButton>
          ) : undefined
        }
      />

      {canMapZalo ? (
        <ContactZaloCard contact={contact} />
      ) : (
        <ContactZaloReadOnlyCard contact={contact} />
      )}

      <div className="flex items-center justify-between">
        <h2 className="font-display text-[16px] font-bold text-ink-900">Học sinh</h2>
        {isOwner ? (
          <HvButton size="sm" onClick={() => setAddStudentOpen(true)}>
            Thêm học sinh
          </HvButton>
        ) : null}
      </div>
      <div className="flex flex-col gap-2">
        {studentsQuery.isPending ? (
          <HvStateBlock state="loading" compact title="Đang tải học sinh…" />
        ) : studentsQuery.isError ? (
          <HvStateBlock
            state="error"
            compact
            title="Không tải được học sinh của người liên hệ"
            action={
              <HvButton
                type="button"
                size="sm"
                variant="ghost"
                onClick={() => void studentsQuery.refetch()}
              >
                Thử lại
              </HvButton>
            }
          />
        ) : students.length === 0 ? (
          <HvStateBlock state="empty" compact title="Người liên hệ này chưa có học sinh nào." />
        ) : (
          students.map((student) => (
            <Link key={student.id} to={`/students/${student.id}`}>
              <HvCard variant="flat" interactive className="flex items-center justify-between">
                <p className="font-display text-[15px] font-bold text-ink-900">
                  {student.full_name}
                </p>
                {student.display_note ? (
                  <HvBadge variant="info">{student.display_note}</HvBadge>
                ) : null}
              </HvCard>
            </Link>
          ))
        )}
      </div>

      <ContactDialog open={editOpen} onOpenChange={setEditOpen} contact={contact} />
      <StudentDialog
        open={addStudentOpen}
        onOpenChange={setAddStudentOpen}
        defaultContactId={contact.id}
      />
    </div>
  );
}
