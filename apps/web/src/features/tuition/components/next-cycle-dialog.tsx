import type { CycleSummary } from "../schemas/cycle-schemas";
import { CycleDraftDialog, type OpenCycleDialogProps } from "./open-cycle-dialog";

export interface NextCycleDialogProps extends OpenCycleDialogProps {
  /** The latest cycle, which the new one follows. */
  previous: CycleSummary;
}

/**
 * "Tạo Đợt n+1" (prototype dialog `next`): the cycle after `previous`,
 * starting at the first uncancelled session after it, with the students of
 * the previous cycle picked by default. Drafts only, like Đợt 1.
 */
export function NextCycleDialog(props: NextCycleDialogProps) {
  return <CycleDraftDialog {...props} kind="next" />;
}
