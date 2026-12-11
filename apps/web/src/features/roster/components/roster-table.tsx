import { Link } from "react-router";

import { HvBadge, HvButton, HvCard, hvTableClasses, HvTableScroll } from "@/components/hv";
import { useBackState } from "@/lib/hooks/use-back-state";
import { cn, formatPhoneLocal } from "@/lib/utils";

import type { Student } from "../schemas/roster-schemas";

const headCell = hvTableClasses.headCell({ sticky: true });
const bodyCell = hvTableClasses.cell();

interface RosterTableProps {
  /**
   * The roster tabs share this table. "all" is the center-wide list without
   * the per-class enrollment columns; "unenrolled" adds the warning badge and
   * the per-row enroll action while the enrollment columns degrade to "—"
   * through the label callbacks.
   */
  variant: "all" | "students" | "unenrolled";
  students: Student[];
  monthNumber: number;
  enrollmentStartLabel: (studentId: string) => string;
  monthSessionCount: (studentId: string) => string;
  /** Edit, delete and enroll actions — the owner's alone. */
  canManage: boolean;
  /** Contact names link to the contact page only for contacts.view_all. */
  canOpenContact: boolean;
  onEnroll: (student: Student) => void;
  onEdit: (student: Student) => void;
  onAnonymize: (student: Student) => void;
}

/** The combined student × contact roster: stacked cards under sm, table above. */
export function RosterTable({
  variant,
  students,
  monthNumber,
  enrollmentStartLabel,
  monthSessionCount,
  canManage,
  canOpenContact,
  onEnroll,
  onEdit,
  onAnonymize,
}: RosterTableProps) {
  // Detail pages return here with the list's filters intact.
  const backState = useBackState();
  const isUnenrolled = variant === "unenrolled";
  const showEnrollmentColumns = variant !== "all";

  function contactName(student: Student, className: string) {
    return canOpenContact ? (
      <Link to={`/contacts/${student.contact_id}`} state={backState} className={className}>
        {student.contact_name}
      </Link>
    ) : (
      <span className={className}>{student.contact_name}</span>
    );
  }

  function actions(student: Student) {
    if (!canManage) return null;
    return (
      <>
        {isUnenrolled ? (
          <HvButton size="sm" onClick={() => onEnroll(student)}>
            Ghi danh vào lớp
          </HvButton>
        ) : null}
        <HvButton variant="ghost" size="sm" onClick={() => onEdit(student)}>
          Sửa
        </HvButton>
        <HvButton variant="danger" size="sm" onClick={() => onAnonymize(student)}>
          Xoá
        </HvButton>
      </>
    );
  }

  return (
    <>
      {/* Stacked cards under sm; the table below takes over from sm up. */}
      <div className="flex flex-col gap-2 sm:hidden">
        {students.map((student) => (
          <HvCard key={student.id} variant="flat" className="flex flex-col gap-2">
            <div className="flex items-center justify-between">
              <Link
                to={`/students/${student.id}`}
                state={backState}
                className="font-display text-[length:var(--text-sm)] font-bold text-ink-900"
              >
                {student.full_name}
              </Link>
              {student.display_note ? (
                <HvBadge variant="info">{student.display_note}</HvBadge>
              ) : null}
            </div>
            {isUnenrolled ? <HvBadge variant="warning">Chưa vào lớp nào</HvBadge> : null}
            {contactName(student, "text-[length:var(--text-xs)] text-ink-500")}
            {student.contact_phone ? (
              <a
                href={`tel:${student.contact_phone}`}
                className="inline-flex min-h-6 items-center self-start text-[length:var(--text-xs)] text-mint-600"
              >
                {formatPhoneLocal(student.contact_phone)}
              </a>
            ) : null}
            {canManage ? <div className="flex gap-2">{actions(student)}</div> : null}
          </HvCard>
        ))}
      </div>

      {/* Prototype table card: rounded-20 + soft shadow, cream-200 header
          band. The inner div scrolls on its own (capped at 62vh) with the
          header row sticky inside it, so long rosters scroll within the
          card while the document keeps its own scroll for the rest of the
          page and the footer. */}
      <HvCard padding="none" className="hidden flex-col sm:flex">
        <HvTableScroll aria-label="Bảng danh sách học sinh" className="max-h-[62vh] overflow-auto">
          <table className="w-full min-w-[640px] border-collapse text-left text-[length:var(--text-body-sm)]">
            {/* Prototype grid 2fr 2fr 1.1fr 1fr 1.6fr as column ratios; the
                center-wide list drops the two enrollment columns. */}
            {showEnrollmentColumns ? (
              <colgroup>
                <col className="w-[26%]" />
                <col className="w-[26%]" />
                <col className="w-[14%]" />
                <col className="w-[13%]" />
                <col className="w-[21%]" />
              </colgroup>
            ) : (
              <colgroup>
                <col className="w-[36%]" />
                <col className="w-[36%]" />
                <col className="w-[28%]" />
              </colgroup>
            )}
            <thead>
              <tr>
                <th className={headCell}>Học sinh</th>
                <th className={headCell}>Người liên hệ</th>
                {showEnrollmentColumns ? (
                  <>
                    <th className={headCell}>Nhập học</th>
                    <th className={headCell}>Buổi T{monthNumber}</th>
                  </>
                ) : null}
                <th className={headCell}>
                  {/* Visually empty per the prototype, but the cells hold the
                      display-note badge too, so the accessible name must
                      cover both. */}
                  <span className="sr-only">Ghi chú và hành động</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {students.map((student) => (
                <tr key={student.id}>
                  <td className={bodyCell}>
                    <Link
                      to={`/students/${student.id}`}
                      state={backState}
                      className="font-extrabold text-ink-900 hover:text-mint-600"
                    >
                      {student.full_name}
                    </Link>
                  </td>
                  <td className={bodyCell}>
                    {contactName(student, "block font-bold hover:text-mint-600")}
                    {student.contact_phone ? (
                      <a
                        href={`tel:${student.contact_phone}`}
                        className="inline-flex min-h-6 items-center text-[length:var(--text-2xs)] text-ink-500 hover:text-mint-600"
                      >
                        {formatPhoneLocal(student.contact_phone)}
                      </a>
                    ) : null}
                  </td>
                  {showEnrollmentColumns ? (
                    <>
                      <td className={cn(bodyCell, "text-ink-500")}>
                        {enrollmentStartLabel(student.id)}
                      </td>
                      <td className={cn(bodyCell, "font-bold")}>{monthSessionCount(student.id)}</td>
                    </>
                  ) : null}
                  <td className={bodyCell}>
                    <div className="flex flex-wrap items-center justify-end gap-2">
                      {student.display_note ? (
                        <HvBadge variant="info">{student.display_note}</HvBadge>
                      ) : null}
                      {isUnenrolled ? (
                        <HvBadge variant="warning" size="sm">
                          Chưa vào lớp nào
                        </HvBadge>
                      ) : null}
                      {actions(student)}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </HvTableScroll>
      </HvCard>
    </>
  );
}
