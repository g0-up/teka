import { startTransition, useEffect, useRef, useState } from "react";

/**
 * Debounced search text: `query` is what the input shows, `q` what the list
 * asks for. `onCommit` runs in the same effect that commits a changed `q`, so
 * a paged list can return to page 1 in the same render. The router applies a
 * URL change inside a transition, so `q` commits in a transition too: an
 * urgent `q` would render first with the old page and fetch it once.
 */
export function useSearch(initial = "", onCommit?: (q: string) => void) {
  const [query, setQuery] = useState(initial);
  const [q, setQ] = useState(initial.trim());
  const committed = useRef(initial.trim());
  const onCommitRef = useRef(onCommit);
  useEffect(() => {
    onCommitRef.current = onCommit;
  });
  useEffect(() => {
    const timer = setTimeout(() => {
      const next = query.trim();
      if (next === committed.current) return;
      committed.current = next;
      startTransition(() => {
        setQ(next);
        onCommitRef.current?.(next);
      });
    }, 300);
    return () => clearTimeout(timer);
  }, [query]);
  // Typed text the debounce has not committed yet: a server-searched list on
  // screen still answers the previous `q`.
  const pending = query.trim() !== q;
  return { query, setQuery, q, pending };
}

export type SearchState = ReturnType<typeof useSearch>;
