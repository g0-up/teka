import { useLocation } from "react-router";

/**
 * Router state for links into a detail page: `HvPageHeader` reads `from` so
 * its back link returns to this exact URL, filters and tab included.
 */
export function useBackState(): { from: string } {
  const { pathname, search } = useLocation();
  return { from: pathname + search };
}
