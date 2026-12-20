import { useEffect, useState } from "react";

/**
 * `value` once it has stopped changing for `delayMs`. Compared by its JSON
 * form, so a fresh object with the same content does not restart the wait.
 */
export function useDebouncedValue<T>(value: T, delayMs: number): T {
  const serialized = JSON.stringify(value);
  const [settled, setSettled] = useState<T>(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(JSON.parse(serialized) as T), delayMs);
    return () => clearTimeout(timer);
  }, [serialized, delayMs]);
  return settled;
}
