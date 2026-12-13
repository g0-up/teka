/** Params that move within one list rather than switch to another one. */
interface ListPosition {
  query?: string;
  page?: number;
  per_page?: number;
}

function listIdentity(params: object): string {
  return JSON.stringify({ ...params, query: undefined, page: undefined, per_page: undefined });
}

/**
 * Placeholder for a paged list keyed by `params`: while only the search text,
 * the page or the page size changes, the previous rows stay on screen; any
 * other change (a tab, a class, a filter) starts blank, so one list's rows and
 * row actions never show under another.
 */
export function keepWhileSearching<P extends ListPosition>(params: P) {
  return <D>(previous: D | undefined, previousQuery?: { queryKey: readonly unknown[] }) => {
    const previousParams = previousQuery?.queryKey.at(-1);
    if (!previousParams || typeof previousParams !== "object") return undefined;
    return listIdentity(previousParams) === listIdentity(params) ? previous : undefined;
  };
}
