import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { renderWithProviders } from "@/test/utils";

import { RefundFields } from "../components/refund-fields";
import { emptyRefundFields, refundPreviewSchema } from "../schemas/refund-schemas";

const preview = refundPreviewSchema.parse({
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

function renderWithoutReasons(canManageCatalog: boolean) {
  return renderWithProviders(
    <RefundFields
      idPrefix="refund"
      preview={preview}
      reasons={[]}
      canManageCatalog={canManageCatalog}
      value={emptyRefundFields}
      onChange={vi.fn()}
    />,
  );
}

describe("RefundFields without any refund reason", () => {
  it("links whoever manages the catalog to its page", () => {
    renderWithoutReasons(true);

    expect(screen.getByRole("link", { name: "Thêm lý do trong danh mục" })).toHaveAttribute(
      "href",
      "/billing-catalog",
    );
  });

  it("keeps the same sentence without a link for anyone else", () => {
    renderWithoutReasons(false);

    expect(screen.getByText(/Thêm lý do trong danh mục/)).toHaveTextContent(
      "Trung tâm chưa có lý do hoàn nào. Thêm lý do trong danh mục. Lý do ngoài danh sách thì không hoàn.",
    );
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });
});
