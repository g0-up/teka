import { useState, type FormEvent } from "react";

import { hvToast } from "@/components/hv";
import { localTodayIso } from "@/lib/utils";

import { enrollmentCreateInputSchema, type Enrollment } from "../schemas/roster-schemas";
import { useCreateEnrollment } from "./use-enrollments";

/** The student and class a dialog has settled on; names only feed the success toast. */
interface EnrollPick {
  studentId: string;
  studentName: string | undefined;
  classId: string;
  className: string;
}

interface UseEnrollSubmitOptions {
  /** Shown when the dialog's own picker is still empty at submit. */
  missingPickError: string;
  /** Closes the dialog, clearing its state, once the enrollment exists. */
  onClose: () => void;
  onSuccess?: (enrollment: Enrollment) => void;
}

/**
 * Start date, form error and the `POST /enrollments` submit shared by the
 * enroll dialogs. The request carries only student, class and start date:
 * the unit price is inherited from the class server-side and never sent.
 */
export function useEnrollSubmit({ missingPickError, onClose, onSuccess }: UseEnrollSubmitOptions) {
  const createMutation = useCreateEnrollment();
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
        hvToast(
          `Đã ghi danh ${pick.studentName ?? "học sinh"} vào ${pick.className} — tính tiền từ buổi có mặt đầu tiên`,
          { variant: "success" },
        );
        onSuccess?.(enrollment);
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
