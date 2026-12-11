import { useState } from "react";

import { HvButton, HvCard, HvSelect, hvToast } from "@/components/hv";
import { Field, FieldLabel } from "@/components/ui/field";
import type { CenterMember } from "@/features/center";
import { apiErrorMessage } from "@/lib/api/errors";

import { useReassignTeacher } from "../hooks/use-classes";
import type { Class, ClassStaff } from "../schemas/roster-schemas";

interface TeacherHandoffCardProps {
  klass: Class;
  members: CenterMember[];
  /** The class's staff rows: they name a teacher the member list omits, such as one awaiting activation. */
  staff?: ClassStaff[];
}

/** Owner-only handoff keeps the teacher's scheduled future sessions in sync server-side. */
export function TeacherHandoffCard({ klass, members, staff = [] }: TeacherHandoffCardProps) {
  const [targetId, setTargetId] = useState("");
  const [arming, setArming] = useState(false);
  const reassign = useReassignTeacher(klass.id);

  const currentTeacherName =
    members.find((member) => member.id === klass.teacher_id)?.full_name ??
    staff.find(
      (row) =>
        row.teacher_id === klass.teacher_id &&
        row.role_key === "giao_vien" &&
        row.ended_at === null,
    )?.teacher_name;
  const targets = members.filter((member) => member.id !== klass.teacher_id);
  const errorMessage = reassign.error
    ? apiErrorMessage(reassign.error, "Không bàn giao được lớp. Thử lại sau.")
    : null;

  function handleTargetChange(next: string) {
    if (next === targetId) return;
    setTargetId(next);
    // A changed target requires a new explicit confirmation.
    setArming(false);
  }

  function confirm() {
    if (!targetId) return;
    reassign.mutate(targetId, {
      onSuccess: (result) => {
        const name = members.find((member) => member.id === result.teacher_id)?.full_name;
        hvToast(name ? `Đã bàn giao lớp cho ${name}` : "Đã bàn giao lớp");
        setArming(false);
        setTargetId("");
      },
    });
  }

  return (
    <HvCard id="teacher-handoff">
      <p className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
        Giáo viên phụ trách
      </p>
      <p className="mt-0.5 text-[length:var(--text-xs)] text-ink-500">
        Giáo viên hiện tại:{" "}
        <span className="font-bold text-ink-700">{currentTeacherName ?? "Không rõ"}</span>. Bàn giao
        sẽ chuyển lớp, lịch học và các buổi <em>đã lên lịch</em> từ hôm nay trở đi sang giáo viên
        mới. Buổi đã dạy, đã huỷ và học phí đã chốt vẫn giữ nguyên.
      </p>
      {targets.length === 0 ? (
        <p className="mt-3 text-[length:var(--text-xs)] text-ink-500">
          Chưa có giáo viên khác trong trung tâm để bàn giao.
        </p>
      ) : (
        <div className="mt-3 flex flex-col gap-3">
          <Field className="max-w-[320px]">
            <FieldLabel htmlFor="handoff-teacher">Bàn giao cho</FieldLabel>
            <HvSelect
              id="handoff-teacher"
              options={targets.map((member) => ({
                value: member.id,
                label: member.is_owner ? `${member.full_name} (chủ trung tâm)` : member.full_name,
              }))}
              value={targetId}
              onValueChange={handleTargetChange}
              placeholder="— Chọn giáo viên —"
              disabled={reassign.isPending}
              searchNoun="giáo viên"
              sheetTitle="Bàn giao cho"
              className="w-full"
            />
          </Field>
          {errorMessage ? (
            <p className="text-[length:var(--text-xs)] text-coral-600">{errorMessage}</p>
          ) : null}
          {arming ? (
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[length:var(--text-xs)] font-bold text-ink-700">
                Bàn giao lớp cho{" "}
                {targets.find((member) => member.id === targetId)?.full_name ?? "giáo viên này"}?
              </span>
              <HvButton size="sm" onClick={confirm} disabled={reassign.isPending}>
                {reassign.isPending ? "Đang bàn giao…" : "Xác nhận bàn giao"}
              </HvButton>
              <HvButton
                size="sm"
                variant="ghost"
                onClick={() => setArming(false)}
                disabled={reassign.isPending}
              >
                Huỷ
              </HvButton>
            </div>
          ) : (
            <div>
              <HvButton
                variant="secondary"
                size="sm"
                onClick={() => setArming(true)}
                disabled={!targetId || reassign.isPending}
              >
                Bàn giao lớp
              </HvButton>
            </div>
          )}
        </div>
      )}
    </HvCard>
  );
}
