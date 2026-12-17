import { describe, expect, it } from "vitest";

import { formatMoney } from "@/lib/utils";

import {
  emptyRefundFields,
  MAX_REFUND_NOTE,
  refundNoteRequired,
  refundPayout,
  type RefundPreview,
  refundPreviewSchema,
  toCreateRefundInput,
  validateRefundFields,
} from "../schemas/refund-schemas";

/** 1.200.000 due and fully paid; 3 sessions left at 200.000 suggest 600.000. */
const preview: RefundPreview = refundPreviewSchema.parse({
  enrollment_id: "enrollment-1",
  enrollment_ended_on: null,
  invoice_id: "invoice-1",
  invoice_status: "paid",
  cycle_id: "cycle-1",
  cycle_no: 2,
  ended_on: "2026-12-17",
  today: "2026-12-17",
  backdated: false,
  remaining_sessions: 3,
  unit_price: 200_000,
  suggested_amount: 600_000,
  max_amount: 1_200_000,
  total_due: 1_200_000,
  paid: 1_200_000,
  new_total: 600_000,
  payout: 600_000,
});

const filled = { ...emptyRefundFields, reason_item_id: "reason-move" };

describe("refundPayout", () => {
  it.each([
    // amount, paid, total due, payout
    [600_000, 1_200_000, 1_200_000, 600_000],
    [600_000, 800_000, 1_200_000, 200_000],
    [600_000, 500_000, 1_200_000, 0],
    [600_000, 0, 1_200_000, 0],
    // Collected beyond the total already: never more than the reduction itself.
    [300_000, 2_000_000, 1_200_000, 300_000],
    [0, 1_200_000, 1_200_000, 0],
  ])("refunding %i with %i paid of %i pays out %i", (amount, paid, totalDue, payout) => {
    expect(refundPayout(amount, paid, totalDue)).toBe(payout);
  });
});

describe("validateRefundFields", () => {
  it("accepts the suggestion with a reason and no note", () => {
    expect(validateRefundFields(filled, preview)).toEqual({});
    expect(refundNoteRequired(filled, preview)).toBe(false);
  });

  it("requires a reason", () => {
    expect(validateRefundFields(emptyRefundFields, preview)).toEqual({
      reason_item_id: "Chọn lý do hoàn",
    });
  });

  it("requires a note once the amount leaves the suggestion", () => {
    const edited = { ...filled, amount: 400_000 };
    expect(validateRefundFields(edited, preview)).toEqual({
      note: "Số tiền khác gợi ý: ghi rõ lý do",
    });
    expect(validateRefundFields({ ...edited, note: "  " }, preview).note).toBe(
      "Số tiền khác gợi ý: ghi rõ lý do",
    );
    expect(validateRefundFields({ ...edited, note: "Nghỉ có báo" }, preview)).toEqual({});
  });

  it("requires a note for a past end date, even at the suggestion", () => {
    const backdated = { ...preview, backdated: true };
    expect(validateRefundFields(filled, backdated)).toEqual({
      note: "Ngày kết thúc đã qua: ghi rõ lý do",
    });
  });

  it("bounds the amount between 0 and the invoice total", () => {
    const bound = `Số tiền hoàn từ 0 tới ${formatMoney(1_200_000)}`;
    expect(validateRefundFields({ ...filled, amount: 1_200_001, note: "x" }, preview).amount).toBe(
      bound,
    );
    expect(validateRefundFields({ ...filled, amount: -1, note: "x" }, preview).amount).toBe(bound);
    expect(validateRefundFields({ ...filled, amount: 1_200_000, note: "x" }, preview)).toEqual({});
    expect(validateRefundFields({ ...filled, amount: 0, note: "x" }, preview)).toEqual({});
  });

  it("caps the note length", () => {
    const long = { ...filled, note: "a".repeat(MAX_REFUND_NOTE + 1) };
    expect(validateRefundFields(long, preview).note).toBe(
      `Ghi chú tối đa ${MAX_REFUND_NOTE} ký tự`,
    );
  });
});

describe("toCreateRefundInput", () => {
  it("sends the suggestion and no note when nothing was edited", () => {
    expect(toCreateRefundInput(filled, preview)).toEqual({
      ended_on: "2026-12-17",
      reason_item_id: "reason-move",
      amount: 600_000,
      note: null,
    });
  });

  it("sends the edited amount and the trimmed note", () => {
    expect(
      toCreateRefundInput({ ...filled, amount: 400_000, note: "  Nghỉ có báo  " }, preview),
    ).toEqual({
      ended_on: "2026-12-17",
      reason_item_id: "reason-move",
      amount: 400_000,
      note: "Nghỉ có báo",
    });
  });
});
