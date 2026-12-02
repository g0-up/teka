import { describe, expect, it } from "vitest";

import { reviewSchema } from "../schemas/billing-schemas";

/** A review payload as an API from before live prior debt sent it. */
const olderReviewPayload = {
  invoices: [
    {
      invoice_id: "invoice-1",
      student_id: "student-1",
      contact_id: "contact-1",
      student_name: "Nguyễn Văn An",
      contact_name: "Nguyễn Thị Bình",
      lines: [],
      opening_balance: 200000,
      current_charge: 600000,
      adjustment_total: 0,
      total_due: 800000,
    },
  ],
  totals: {
    student_count: 1,
    total_opening: 200000,
    total_charge: 600000,
    total_adjustment: 0,
    total_due: 800000,
  },
};

describe("reviewSchema", () => {
  it("reads missing prior debt from an older API as zero instead of failing", () => {
    const review = reviewSchema.parse(olderReviewPayload);
    expect(review.invoices[0]?.prior_outstanding).toBe(0);
    expect(review.totals.total_prior_outstanding).toBe(0);
    expect(review.prior_only).toEqual([]);
  });

  it("keeps the prior debt the API sends", () => {
    const review = reviewSchema.parse({
      ...olderReviewPayload,
      invoices: [{ ...olderReviewPayload.invoices[0], prior_outstanding: -50000 }],
      totals: { ...olderReviewPayload.totals, total_prior_outstanding: -50000 },
    });
    expect(review.invoices[0]?.prior_outstanding).toBe(-50000);
    expect(review.totals.total_prior_outstanding).toBe(-50000);
  });
});
