import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import { HvBadge, HvButton, HvCard, HvPageHeader, HvStateBlock } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { ApiError } from "@/lib/api/errors";
import { formatMoney, formatPhoneLocal } from "@/lib/utils";

import { AnonymizeStudentDialog } from "../components/anonymize-student-dialog";
import { EndEnrollmentDialog } from "../components/end-enrollment-dialog";
import { EnrollStudentDialog } from "../components/enroll-student-dialog";
import { StudentDialog } from "../components/student-dialog";
import { useEnrollmentsList } from "../hooks/use-enrollments";
import { useStudent } from "../hooks/use-students";
import type { Enrollment } from "../schemas/roster-schemas";

/** Student header, its owning contact, and the enrollment list with enroll/end actions. */
export function StudentDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { data: student, isPending, isError, error, refetch } = useStudent(id);
  const { data: enrollmentsPage } = useEnrollmentsList({ student_id: id, per_page: 50 });
  const enrollments = enrollmentsPage?.items ?? [];
  const [editOpen, setEditOpen] = useState(false);
  const [anonymizeOpen, setAnonymizeOpen] = useState(false);
  const [enrollOpen, setEnrollOpen] = useState(false);
  const [ending, setEnding] = useState<Enrollment | undefined>(undefined);
  // Student records are owner-managed center data: only the owner edits,
  // deletes or enrolls. Ending an enrollment is the `enrollments.end` key the
  // API routes on (the owner holds it too); a refund on the way out stays
  // the owner's, decided inside the dialog. The contact page needs
  // contacts.view_all, so without it the contact name is plain text.
  const { isOwner, has } = useCenterContext();
  const canEndEnrollment = has("enrollments.end");
  const canOpenContact = has("contacts.view_all");
  // The student list is the default way back, but only for a viewer it would
  // not bounce. A teacher opening the student from a class roster still gets a
  // link back to that class through the opening link's `state.from`.
  const canOpenStudentList = has("students.list");

  if (isPending) {
    return <HvStateBlock state="loading" title="Đang tải học sinh" />;
  }

  // Only a 404 (or an empty success) means the student is gone; any other
  // failure is a load error the user can retry, not a missing record.
  const notFound = isError ? error instanceof ApiError && error.status === 404 : !student;
  if (notFound) {
    return <HvStateBlock state="empty" title="Không tìm thấy học sinh." />;
  }

  if (isError || !student) {
    return (
      <HvStateBlock state="error" title="Không tải được học sinh" onRetry={() => void refetch()} />
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <HvPageHeader
        level="detail"
        back={{ to: canOpenStudentList ? "/students" : undefined, label: "Quay lại" }}
        title={student.full_name}
        meta={
          student.display_note ? (
            <HvBadge variant="info">{student.display_note}</HvBadge>
          ) : undefined
        }
        description={
          <>
            {canOpenContact ? (
              <Link
                to={`/contacts/${student.contact_id}`}
                className="inline-block text-[length:var(--text-body-sm)] text-ink-500 hover:text-mint-600"
              >
                {student.contact_name}
              </Link>
            ) : (
              <span className="inline-block text-[length:var(--text-body-sm)] text-ink-500">
                {student.contact_name}
              </span>
            )}
            {student.contact_phone ? (
              <>
                {" · "}
                <a
                  href={`tel:${student.contact_phone}`}
                  className="text-[length:var(--text-body-sm)] font-bold text-mint-600 underline-offset-4 hover:underline"
                >
                  {formatPhoneLocal(student.contact_phone)}
                </a>
              </>
            ) : null}
          </>
        }
        actions={
          isOwner ? (
            <>
              <HvButton variant="ghost" size="sm" onClick={() => setEditOpen(true)}>
                Sửa
              </HvButton>
              <HvButton variant="danger" size="sm" onClick={() => setAnonymizeOpen(true)}>
                Xoá
              </HvButton>
            </>
          ) : undefined
        }
      />

      <div className="flex items-center justify-between">
        <h2 className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
          Ghi danh
        </h2>
        {isOwner ? (
          <HvButton size="sm" onClick={() => setEnrollOpen(true)}>
            Ghi danh vào lớp
          </HvButton>
        ) : null}
      </div>
      <div className="flex flex-col gap-2">
        {enrollments.map((enrollment) => (
          <HvCard key={enrollment.id} variant="flat" className="flex items-center justify-between">
            <div>
              <p className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
                {enrollment.class_name}
              </p>
              <p className="text-[length:var(--text-xs)] text-ink-500">
                {enrollment.started_on} — {enrollment.ended_on ?? "Đang học"} ·{" "}
                {formatMoney(enrollment.unit_price)}
              </p>
            </div>
            {canEndEnrollment && !enrollment.ended_on ? (
              <HvButton variant="ghost" size="sm" onClick={() => setEnding(enrollment)}>
                Kết thúc ghi danh
              </HvButton>
            ) : null}
          </HvCard>
        ))}
        {enrollments.length === 0 ? (
          <p className="text-[length:var(--text-xs)] text-ink-500">
            Học sinh chưa được ghi danh vào lớp nào.
          </p>
        ) : null}
      </div>

      <StudentDialog open={editOpen} onOpenChange={setEditOpen} student={student} />
      <AnonymizeStudentDialog
        open={anonymizeOpen}
        onOpenChange={setAnonymizeOpen}
        student={student}
        onSuccess={() => void navigate("/students", { replace: true })}
      />
      <EnrollStudentDialog open={enrollOpen} onOpenChange={setEnrollOpen} studentId={student.id} />
      {ending ? (
        <EndEnrollmentDialog
          open={Boolean(ending)}
          onOpenChange={(open) => {
            if (!open) {
              setEnding(undefined);
            }
          }}
          enrollment={ending}
        />
      ) : null}
    </div>
  );
}
