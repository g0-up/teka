import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { HvCard } from "@/components/hv";

describe("HvCard", () => {
  it("pads the card by default", () => {
    render(<HvCard data-testid="card">Nội dung</HvCard>);
    const card = screen.getByTestId("card");

    expect(card).toHaveClass("p-[var(--pad-card)]");
    expect(card).toHaveClass("border-line-100", "shadow-soft-md");
  });

  it('drops padding and clips without becoming a scroll container for padding="none"', () => {
    render(
      <HvCard data-testid="card" padding="none">
        <table />
      </HvCard>,
    );
    const card = screen.getByTestId("card");

    expect(card).toHaveClass("p-0", "overflow-clip");
    // `overflow-hidden` would make the card a scroll container and unstick a
    // `sticky` action bar placed inside it.
    expect(card).not.toHaveClass("overflow-hidden");
    expect(card).not.toHaveClass("p-[var(--pad-card)]");
  });

  it("keeps the variant surface with no padding", () => {
    render(<HvCard data-testid="card" variant="flat" padding="none" />);

    expect(screen.getByTestId("card")).toHaveClass("border-line-200", "p-0");
  });
});
