import { CopyIcon } from "lucide-react";
import { Link } from "react-router";

import { HvBadge, HvButton, HvPageHeader, hvToast } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { copyToClipboard } from "@/lib/utils";

import { phaseLabel, phaseVariant } from "../lib/class-labels";
import type { Class } from "../schemas/roster-schemas";
import { OpenPlaceholderPeriodButton } from "./open-placeholder-period-button";

interface ClassDetailHeaderProps {
  klass: Class;
  canWrite: boolean;
  onEdit: () => void;
}

/**
 * Back link, name, code with a copy button, phase badge and edit action. An
 * owner also gets the billing shortcut while the teacher awaits activation.
 */
export function ClassDetailHeader({ klass, canWrite, onEdit }: ClassDetailHeaderProps) {
  const { has, isOwner } = useCenterContext();
  const showOpenPeriod = isOwner && klass.teacher_placeholder;
  // The catalog page is gated on courses.read; without it the chip informs
  // instead of linking somewhere the member would bounce off.
  const canOpenCourse = has("courses.read");
  const courseChipClassName =
    "inline-flex items-center gap-1 rounded-full bg-sky-50 px-2.5 py-0.5 font-display text-[length:var(--text-2xs)] font-bold text-sky-700";
  async function handleCopy() {
    const copied = await copyToClipboard(klass.code);
    if (copied) {
      hvToast("Đã sao chép mã lớp", { variant: "success" });
    } else {
      hvToast("Không sao chép được mã lớp", { variant: "danger" });
    }
  }

  return (
    <HvPageHeader
      level="detail"
      back={{ to: "/classes", label: "Quay lại danh sách lớp" }}
      title={klass.name}
      meta={
        <HvBadge variant={phaseVariant[klass.phase]} dot>
          {phaseLabel[klass.phase]}
        </HvBadge>
      }
      description={
        <div className="flex flex-wrap items-center gap-2">
          <span>Mã lớp: {klass.code}</span>
          <button
            type="button"
            onClick={() => void handleCopy()}
            disabled={klass.code === ""}
            className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] px-1.5 py-0.5 font-display text-[length:var(--text-2xs)] font-bold text-mint-600 hover:bg-mint-50 disabled:opacity-50"
          >
            <CopyIcon aria-hidden="true" className="size-3.5" />
            Sao chép
          </button>
          {klass.course && canOpenCourse ? (
            <Link
              to={`/courses/${klass.course.id}`}
              className={`${courseChipClassName} hover:bg-sky-100`}
            >
              Khóa: {klass.course.code} · {klass.course.name}
            </Link>
          ) : klass.course ? (
            <span className={courseChipClassName}>
              Khóa: {klass.course.code} · {klass.course.name}
            </span>
          ) : null}
        </div>
      }
      actions={
        canWrite || showOpenPeriod ? (
          <>
            {showOpenPeriod ? <OpenPlaceholderPeriodButton teacherId={klass.teacher_id} /> : null}
            {canWrite ? (
              <HvButton variant="secondary" onClick={onEdit}>
                Sửa lớp
              </HvButton>
            ) : null}
          </>
        ) : undefined
      }
    />
  );
}
