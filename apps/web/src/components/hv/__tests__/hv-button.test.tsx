import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { HvButton } from "@/components/hv";
import type { HvButtonSize, HvButtonVariant } from "@/components/hv";

const VARIANTS: HvButtonVariant[] = [
  "primary",
  "secondary",
  "reward",
  "danger",
  "ghost",
  "outline",
  "danger-outline",
];
const SIZES: HvButtonSize[] = ["xs", "sm", "md", "lg"];

const VARIANT_BG_CLASS: Record<HvButtonVariant, string> = {
  primary: "bg-mint-400",
  secondary: "bg-sky-300",
  reward: "bg-sun-400",
  danger: "bg-coral-400",
  ghost: "bg-white",
  outline: "bg-transparent",
  "danger-outline": "bg-transparent",
};

// `null`: the variant has no press shadow at all (the outlines are flat bordered actions).
const VARIANT_PRESS_SHADOW: Record<HvButtonVariant, string | null> = {
  primary: "shadow-press-mint",
  secondary: "shadow-press-sky",
  reward: "shadow-press-sun",
  danger: "shadow-press-coral",
  ghost: "shadow-[0_var(--press-depth)_0_var(--line-300),inset_0_0_0_2px_var(--line-200)]",
  outline: null,
  "danger-outline": null,
};

const SIZE_MIN_HEIGHT: Record<HvButtonSize, string> = {
  xs: "min-h-8",
  sm: "min-h-[44px]",
  md: "min-h-[56px]",
  lg: "min-h-[64px]",
};

// Every variant collapses its press shadow on `:active`; ghost's press
// shadow is the outer chunky drop, so its active state instead collapses to
// just the inset border (see hv-button.tsx).
const VARIANT_ACTIVE_SHADOW: Record<HvButtonVariant, string | null> = {
  primary: "active:shadow-none",
  secondary: "active:shadow-none",
  reward: "active:shadow-none",
  danger: "active:shadow-none",
  ghost: "active:shadow-[inset_0_0_0_2px_var(--line-200)]",
  outline: null,
  "danger-outline": null,
};

describe("HvButton", () => {
  const cases = VARIANTS.flatMap((variant) => SIZES.map((size) => [variant, size] as const));

  it.each(cases)("renders %s / %s with the design system classes", (variant, size) => {
    render(
      <HvButton variant={variant} size={size}>
        {`${variant}-${size}`}
      </HvButton>,
    );
    const button = screen.getByRole("button", { name: `${variant}-${size}` });

    expect(button).toHaveClass(VARIANT_BG_CLASS[variant]);
    expect(button).toHaveClass(SIZE_MIN_HEIGHT[size]);
    expect(button).toHaveClass("font-display");
    const pressShadow = VARIANT_PRESS_SHADOW[variant];
    const activeShadow = VARIANT_ACTIVE_SHADOW[variant];
    if (pressShadow === null || activeShadow === null) {
      expect(button.className).not.toMatch(/(^|\s)(active:)?shadow-/);
    } else {
      expect(button.className).toContain(pressShadow);
      expect(button.className).toContain(activeShadow);
    }
    expect(button).toHaveAttribute("data-hv-variant", variant);
    expect(button.className).toContain("active:translate-y-[var(--press-depth)]");
  });

  it("expands to fill its container and renders leading/trailing icons", () => {
    render(
      <HvButton
        block
        icon={<span data-testid="icon-left" />}
        iconRight={<span data-testid="icon-right" />}
      >
        Lưu
      </HvButton>,
    );

    expect(screen.getByRole("button", { name: "Lưu" })).toHaveClass("w-full");
    expect(screen.getByTestId("icon-left")).toBeInTheDocument();
    expect(screen.getByTestId("icon-right")).toBeInTheDocument();
  });

  it("disables interaction and applies the disabled styling", () => {
    render(<HvButton disabled>Không khả dụng</HvButton>);
    const button = screen.getByRole("button", { name: "Không khả dụng" });

    expect(button).toBeDisabled();
    expect(button.className).toContain("disabled:bg-line-200");
    expect(button.className).toContain("disabled:cursor-not-allowed");
  });

  it("draws the outline variant as a bordered, unfilled action", () => {
    render(
      <HvButton variant="outline" size="xs">
        Sửa
      </HvButton>,
    );
    const button = screen.getByRole("button", { name: "Sửa" });

    expect(button).toHaveClass("border-[1.5px]", "border-line-200", "text-ink-700");
    expect(button.className).toContain("hover:text-mint-600");
    expect(button).toHaveClass("rounded-[var(--radius-xs)]", "font-extrabold");
    expect(button).not.toHaveClass("rounded-lg");
    expect(button).not.toHaveClass("font-bold");
  });

  it("draws the danger-outline variant in AA coral text", () => {
    render(
      <HvButton variant="danger-outline" size="xs">
        Xoá
      </HvButton>,
    );
    const button = screen.getByRole("button", { name: "Xoá" });

    expect(button).toHaveClass("border-[1.5px]", "border-line-200", "text-coral-600");
    expect(button.className).toContain("hover:bg-coral-100");
    expect(button).not.toHaveClass("text-coral-500");
  });

  it("keeps data-hv-variant authoritative over caller attributes", () => {
    render(
      <HvButton variant="danger" {...{ "data-hv-variant": "primary" }}>
        Xoá
      </HvButton>,
    );

    expect(screen.getByRole("button", { name: "Xoá" })).toHaveAttribute(
      "data-hv-variant",
      "danger",
    );
  });
});
