import { useState, type FormEvent } from "react";

import { hvToast } from "@/components/hv";
import { useCreateEnrolmentInvoice } from "@/features/tuition";
import { localTodayIso } from "@/lib/utils";

import { enrollmentCreateInputSchema, type Enrollment } from "../schemas/roster-schemas";
import { useCreateEnrollment } from "./use-enrollments";

/** The student and class a dialog has settled on; names only feed the success toast. */
interface EnrollPick {
  studentId: string;
  studentName: string | undefined;
  classId: string;
  className: string;
  /** The class collects tuition by cycle: the student's draft invoice follows the enrolment. */
  cycle: boolean;
}

interface UseEnrollSubmitOptions {
  /** Shown when the dialog's own picker is still empty at submit. */
  missingPickError: string;
  /** Closes the dialog, clearing its state, once the enrollment exists. */
  onClose: () => void;
  onSuccess?: (enrollment: Enrollment) => void;
  /**
   * The viewer is the owner, the only one who may create a cycle invoice:
   * enrolling in a cycle class then also creates the student's draft
   * invoice in the cycle holding their first session.
   */
  createCycleInvoice?: boolean;
}

const CYCLE_INVOICE_FAILED =
  "Đã ghi danh nhưng chưa tạo được hoá đơn đợt. Vào tab Học phí của lớp để tạo lại.";

/**
 * Start date, form error and the `POST /enrollments` submit shared by the
 * enroll dialogs. The request carries only student, class and start date:
 * the unit price is inherited from the class server-side and never sent.
 */
export function useEnrollSubmit({
  missingPickError,
  onClose,
  onSuccess,
  createCycleInvoice = false,
}: UseEnrollSubmitOptions) {
  const createMutation = useCreateEnrollment();
  const invoiceMutation = useCreateEnrolmentInvoice();
  const [startedOn, setStartedOn] = useState(localTodayIso);
  const [error, setError] = useState<string | null>(null);

  function reset() {
    setStartedOn(localTodayIso());
    setError(null);
  }

  function submit(event: FormEvent, pick: EnrollPick | undefined) {
    event.preventDefault();
    setError(null);
    if (!pick) {
      setError(missingPickError);
      return;
    }
    const parsed = enrollmentCreateInputSchema.safeParse({
      student_id: pick.studentId,
      class_id: pick.classId,
      started_on: startedOn,
    });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "Dữ liệu không hợp lệ");
      return;
    }
    createMutation.mutate(parsed.data, {
      onSuccess: (enrollment) => {
        onClose();
        const name = pick.studentName ?? "học sinh";
        hvToast(
          pick.cycle
            ? `Đã ghi danh ${name} vào ${pick.className}`
            : `Đã ghi danh ${name} vào ${pick.className} — tính tiền từ buổi có mặt đầu tiên`,
          { variant: "success" },
        );
        onSuccess?.(enrollment);
        if (pick.cycle && createCycleInvoice) {
          // A second call: when it fails the enrolment stands and the class's
          // roster card lists the student under "Chưa có phiếu đợt này".
          invoiceMutation.mutate(
            {
              classId: pick.classId,
              enrollmentId: enrollment.id,
              startedOn: enrollment.started_on,
            },
            {
              onSuccess: (target) => {
                if (target) {
                  hvToast(`Đã tạo hoá đơn nháp Đợt ${target.cycle.no} cho ${name}.`, {
                    variant: "success",
                  });
                }
              },
              onError: () => hvToast(CYCLE_INVOICE_FAILED, { variant: "danger", duration: 8000 }),
            },
          );
        }
      },
      onError: (err) => {
        setError(err instanceof Error ? err.message : "Không thể ghi danh");
      },
    });
  }

  return {
    startedOn,
    setStartedOn,
    error,
    reset,
    submit,
    isPending: createMutation.isPending,
  };
}
