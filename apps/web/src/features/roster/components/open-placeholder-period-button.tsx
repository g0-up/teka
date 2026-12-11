import { useNavigate } from "react-router";

import { HvButton, hvToast } from "@/components/hv";
import { useOpenPeriodFor } from "@/features/billing";

interface OpenPlaceholderPeriodButtonProps {
  teacherId: string;
}

/**
 * The class's teacher came from a roster import and has not accepted an
 * invitation, so nobody can open its billing period from the billing page.
 * The owner opens this month's period on its behalf and lands on its review.
 */
export function OpenPlaceholderPeriodButton({ teacherId }: OpenPlaceholderPeriodButtonProps) {
  const navigate = useNavigate();
  const openPeriod = useOpenPeriodFor();

  function handleClick() {
    openPeriod.mutate(teacherId, {
      onSuccess: (period) => void navigate(`/billing/${period.id}`),
      onError: () => hvToast("Không mở được kỳ học phí", { variant: "danger" }),
    });
  }

  return (
    <HvButton variant="secondary" onClick={handleClick} disabled={openPeriod.isPending}>
      Mở kỳ học phí tháng này
    </HvButton>
  );
}
