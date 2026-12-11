import { HvCard } from "@/components/hv";

import type { PriorOnlyStudent } from "../schemas/billing-schemas";
import { PriorOutstandingAmount } from "./prior-outstanding-amount";

export interface PriorOnlyListProps {
  students: PriorOnlyStudent[];
}

/**
 * Students with debt (or credit) on the same teacher's earlier periods but
 * no fee this period — usually ones who have left. They have no invoice
 * here, so they sit apart from the review rows with nothing to adjust, yet
 * the footer's "Nợ kỳ trước" counts them: reminders still ask their
 * families to pay.
 */
export function PriorOnlyList({ students }: PriorOnlyListProps) {
  if (students.length === 0) {
    return null;
  }

  return (
    <section aria-labelledby="prior-only-heading">
      <HvCard variant="flat" padding="sm">
        <h2
          id="prior-only-heading"
          className="font-display text-[length:var(--text-sm)] font-bold text-ink-900"
        >
          Chỉ còn nợ kỳ trước ({students.length})
        </h2>
        <p className="mt-1 text-[length:var(--text-xs)] text-ink-500">
          Không có học phí kỳ này nhưng vẫn còn nợ hoặc dư từ các kỳ trước.
        </p>
        <ul className="mt-3 flex flex-col divide-y divide-line-100">
          {students.map((student) => (
            <li
              key={student.student_id}
              className="flex items-center justify-between gap-3 py-2 text-[length:var(--text-xs)]"
            >
              <div>
                <p className="font-bold text-ink-900">{student.student_name}</p>
                <p className="text-[length:var(--text-2xs)] text-ink-500">{student.contact_name}</p>
              </div>
              <PriorOutstandingAmount
                amount={student.prior_outstanding}
                className="font-semibold"
              />
            </li>
          ))}
        </ul>
      </HvCard>
    </section>
  );
}
