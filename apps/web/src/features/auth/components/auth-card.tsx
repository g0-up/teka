import type { ReactNode } from "react";

import { HvCard } from "@/components/hv";

/** The phone-width raised card every public account page sits in. */
export function AuthCard({ children }: { children: ReactNode }) {
  return (
    <HvCard variant="raised" padding="lg" className="mx-auto w-full max-w-[var(--w-phone)]">
      {children}
    </HvCard>
  );
}
