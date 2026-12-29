import { useEffect, useState } from "react";
import { useSearchParams } from "react-router";

import { withFirstPage } from "@/lib/hooks/use-page-params";

const DEBOUNCE_MS = 300;

/**
 * A list page's search box, debounced into `?q`. `query` drives the input,
 * `urlQuery` the request; a new term returns the list to page 1 in the same
 * URL write.
 */
export function useUrlSearchQuery() {
  const [searchParams, setSearchParams] = useSearchParams();
  const urlQuery = searchParams.get("q") ?? "";
  const [query, setQuery] = useState(urlQuery);

  useEffect(() => {
    // Arm the timer only while the input and the URL actually disagree.
    // `setSearchParams` gets a new identity on every URL change, so without
    // this guard the effect re-arms a write after each navigation — and a
    // timer that fires across someone else's URL write (enrolling switches
    // `class_id`) reverts it: react-router's functional updater receives the
    // params memoized at the setter's render, not the live URL.
    if (query === urlQuery) {
      return;
    }
    const timer = setTimeout(() => {
      setSearchParams(
        (prev) => {
          const next = withFirstPage(new URLSearchParams(prev));
          if (query) {
            next.set("q", query);
          } else {
            next.delete("q");
          }
          return next;
        },
        { replace: true },
      );
    }, DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [query, urlQuery, setSearchParams]);

  return { query, setQuery, urlQuery };
}
