import * as React from "react";
import { cva } from "class-variance-authority";

import { cn } from "@/lib/utils";

export type HvCardVariant = "raised" | "flat" | "sunken";
export type HvCardPadding = "none" | "sm" | "md" | "lg";
/** Elements a card may render as, so a card keeps its section or list semantics. */
export type HvCardElement = "div" | "section" | "ul";

const hvCardVariants = cva("rounded-[var(--radius-xl)] bg-white", {
  variants: {
    variant: {
      raised: "border border-line-100 shadow-soft-md",
      flat: "border border-line-200",
      sunken: "border-0 bg-cream-200",
    },
    padding: {
      // Edge-to-edge content such as a table. `overflow-clip` trims it to the
      // rounded corners without making the card a scroll container, so a
      // `sticky` descendant still sticks to the viewport. The clip would cut
      // the outer focus ring of an `HvTableScroll` filling the card, so that
      // region draws its ring inside instead. Unlike `overflow-hidden`, a clip
      // keeps a flex or grid item's automatic minimum width at its content's
      // width, so `min-w-0` lets a wide table scroll inside instead of
      // widening the page.
      none: "min-w-0 overflow-clip p-0 [&_[role=region]:focus-visible]:ring-inset",
      sm: "p-[var(--space-3)]",
      md: "p-[var(--pad-card)]",
      lg: "p-[var(--space-6)]",
    },
    interactive: {
      true: cn(
        "cursor-pointer transition-[transform,box-shadow] duration-[var(--dur-fast)] ease-[var(--ease-out)]",
        "hover:-translate-y-0.5 hover:shadow-soft-lg active:translate-y-0 active:shadow-soft-sm",
      ),
      false: "",
    },
  },
  defaultVariants: {
    variant: "raised",
    padding: "md",
    interactive: false,
  },
});

export interface HvCardProps extends React.HTMLAttributes<HTMLElement> {
  /** Rendered element. Defaults to "div"; use "section" for a titled card, "ul" for a list card. */
  as?: HvCardElement;
  /** Surface treatment. Defaults to "raised". */
  variant?: HvCardVariant;
  /** Inner padding scale. Defaults to "md" (20px); "none" for edge-to-edge tables. */
  padding?: HvCardPadding;
  /** Adds hover/active affordances for clickable cards. */
  interactive?: boolean;
}

export const HvCard = React.forwardRef<HTMLElement, HvCardProps>(
  (
    {
      as: Element = "div",
      className,
      variant = "raised",
      padding = "md",
      interactive = false,
      ...rest
    },
    ref,
  ) => (
    <Element
      // Each allowed tag is an HTMLElement; the union of their specific ref
      // types is not assignable from `Ref<HTMLElement>` without this cast.
      ref={ref as React.Ref<HTMLDivElement & HTMLUListElement>}
      className={cn(hvCardVariants({ variant, padding, interactive }), className)}
      {...rest}
    />
  ),
);
HvCard.displayName = "HvCard";
