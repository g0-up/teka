import { HvScoreInput, type HvScoreInputDirection, type ParsedScore } from "@/components/hv";

import type { RowCell } from "../hooks/use-row-cells";

/** The draft callbacks every editable score cell reports to, keyed by the cell's draft key. */
export interface ScoreInputCellHandlers {
  onRawChange: (key: string, raw: string) => void;
  onCommit: (key: string, parsed: ParsedScore) => void;
  onNavigate: (key: string, direction: HvScoreInputDirection) => void;
  registerInput: (key: string, element: HTMLInputElement | null) => void;
}

interface ScoreInputCellProps extends ScoreInputCellHandlers {
  cell: RowCell;
  studentName: string;
}

/**
 * One editable score: an `HvScoreInput` bound to a draft cell, labelled with
 * the component and student so a screen reader names it outside its row.
 */
export function ScoreInputCell({
  cell,
  studentName,
  onRawChange,
  onCommit,
  onNavigate,
  registerInput,
}: ScoreInputCellProps) {
  return (
    <HvScoreInput
      ref={(element) => registerInput(cell.key, element)}
      size="sm"
      aria-label={`Điểm ${cell.componentName} ${studentName}`}
      value={cell.raw}
      state={cell.state}
      onChange={(raw) => onRawChange(cell.key, raw)}
      onCommit={(parsed) => onCommit(cell.key, parsed)}
      onNavigate={(direction) => onNavigate(cell.key, direction)}
    />
  );
}
