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

    expect(card).toHaveClass("p-0", "overflow-clip", "min-w-0");
    // `overflow-hidden` would make the card a scroll container and unstick a
    // `sticky` action bar placed inside it.
    expect(card).not.toHaveClass("overflow-hidden");
    expect(card).not.toHaveClass("p-[var(--pad-card)]");
  });

  it("keeps the variant surface with no padding", () => {
    render(<HvCard data-testid="card" variant="flat" padding="none" />);

    expect(screen.getByTestId("card")).toHaveClass("border-line-200", "p-0");
  });

  it("draws a table region's focus ring inside an edge-to-edge card", () => {
    render(<HvCard data-testid="card" padding="none" />);

    // The clip would otherwise cut the region's outer ring.
    expect(screen.getByTestId("card")).toHaveClass("[&_[role=region]:focus-visible]:ring-inset");
  });

  it("renders as a section that keeps its accessible name", () => {
    render(
      <HvCard as="section" aria-label="Thông tin buổi">
        Nội dung
      </HvCard>,
    );

    expect(screen.getByRole("region", { name: "Thông tin buổi" }).tagName).toBe("SECTION");
  });

  it("renders as a list and forwards the ref to that element", () => {
    const ref = { current: null as HTMLElement | null };
    render(
      <HvCard as="ul" ref={ref} padding="none">
        <li>Một</li>
      </HvCard>,
    );

    expect(screen.getByRole("list")).toBe(ref.current);
    expect(ref.current?.tagName).toBe("UL");
  });
});
