import { Link } from "react-router";

import { HvCard, HvPagination, HvStateBlock, hvTableClasses, HvTableScroll } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { useBackState } from "@/lib/hooks/use-back-state";
import { useClampPage, usePageParams } from "@/lib/hooks/use-page-params";
import { cn, formatPhoneLocal } from "@/lib/utils";

import { useEnrollmentsList } from "../hooks/use-enrollments";
import { useStudentsList } from "../hooks/use-students";
import { formatFullDate } from "../lib/roster-format";
import type { Class } from "../schemas/roster-schemas";

const headCell = hvTableClasses.headCell({ sticky: true });
const bodyCell = hvTableClasses.cell();

/**
 * Active enrollments of the class, one page at a time. The contact columns
 * come from the students list, asked for exactly the students on this page,
 * which only members holding `students.list` may read; the roster itself
 * still renders for everyone who can open the class.
 */
export function ClassStudentsTab({ klass }: { klass: Class }) {
  // The student page links back here, to this class tab.
  const backState = useBackState();
  const { has, isOwner } = useCenterContext();
  const { page, perPage, setPage, setPerPage } = usePageParams();
  const enrollments = useEnrollmentsList({
    class_id: klass.id,
    active: true,
    page,
    per_page: perPage,
  });
  const meta = enrollments.data?.meta;
  useClampPage(meta, setPage);
  const rows = enrollments.data?.items ?? [];
  const total = meta?.total ?? rows.length;
  const canReadStudents = has("students.list");
  // A page never holds more ids than the page size (100 at most, the API's cap).
  const studentIds = [...new Set(rows.map((enrollment) => enrollment.student_id))];
  const students = useStudentsList(
    { ids: studentIds, per_page: perPage },
    { enabled: canReadStudents && studentIds.length > 0 },
  );
  const contactByStudent = new Map(
    (students.data?.items ?? []).map((student) => [student.id, student] as const),
  );

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
          Học viên ({total})
        </h2>
        {/* Teachers do not enroll students, so only the owner gets the way into the students page to add one. */}
        {isOwner ? (
          <Link
            to={`/students?class_id=${klass.id}`}
            className="font-display text-[length:var(--text-xs)] font-bold text-mint-600 hover:underline"
          >
            Thêm học viên
          </Link>
        ) : null}
      </div>

      {enrollments.isPending ? (
        <HvStateBlock state="loading" title="Đang tải học viên" />
      ) : enrollments.isError ? (
        <HvStateBlock
          state="error"
          title="Không tải được danh sách học viên"
          description="Kiểm tra kết nối rồi thử lại."
          onRetry={() => void enrollments.refetch()}
        />
      ) : rows.length === 0 ? (
        <HvStateBlock
          state="empty"
          title="Lớp chưa có học viên. Bật “Cần tuyển sinh” để đưa lớp vào danh sách tuyển sinh."
        />
      ) : (
        <>
          <HvCard variant="flat" padding="none">
            <HvTableScroll aria-label="Bảng học sinh của lớp">
              <table className="w-full min-w-[640px] border-collapse text-left text-[length:var(--text-body-sm)]">
                <thead>
                  <tr>
                    <th className={headCell}>Học viên</th>
                    <th className={headCell}>Phụ huynh</th>
                    <th className={headCell}>Điện thoại</th>
                    <th className={headCell}>Ngày vào lớp</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((enrollment) => {
                    const student = contactByStudent.get(enrollment.student_id);
                    return (
                      <tr key={enrollment.id}>
                        <td className={cn(bodyCell, "font-extrabold text-ink-900")}>
                          <Link
                            to={`/students/${enrollment.student_id}`}
                            state={backState}
                            className="hover:text-mint-600"
                          >
                            {enrollment.student_name}
                          </Link>
                        </td>
                        <td className={cn(bodyCell, "text-ink-500")}>
                          {student?.contact_name ?? "—"}
                        </td>
                        <td className={cn(bodyCell, "text-ink-500")}>
                          {student?.contact_phone ? formatPhoneLocal(student.contact_phone) : "—"}
                        </td>
                        <td className={cn(bodyCell, "text-ink-500")}>
                          {formatFullDate(enrollment.started_on)}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </HvTableScroll>
          </HvCard>
          {meta ? (
            <HvPagination
              meta={meta}
              label="học viên của lớp"
              onPageChange={setPage}
              onPerPageChange={setPerPage}
              className="px-0"
            />
          ) : null}
        </>
      )}
    </div>
  );
}
