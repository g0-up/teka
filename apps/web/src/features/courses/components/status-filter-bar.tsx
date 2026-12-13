import { HvSegmented } from "@/components/hv";

export interface StatusFilterOption<T extends string> {
  value: T;
  label: string;
}

export interface StatusFilterBarProps<T extends string> {
  options: readonly StatusFilterOption<T>[];
  value: T;
  onValueChange: (value: T) => void;
  /** How many rows each option would list; an option without a count shows its label alone. */
  counts: Partial<Record<T, number | undefined>>;
}

/**
 * Single-select status filter for the course and path catalogs. Each option
 * carries the size of the set it would list once that count has loaded; the
 * catalog itself is filtered and paged on the server.
 */
export function StatusFilterBar<T extends string>({
  options,
  value,
  onValueChange,
  counts,
}: StatusFilterBarProps<T>) {
  return (
    <HvSegmented
      aria-label="Lọc theo trạng thái"
      options={options.map((option) => {
        const count = counts[option.value];
        return {
          value: option.value,
          label:
            count === undefined ? (
              option.label
            ) : (
              <>
                {option.label} <span className="tabular-nums">{count}</span>
              </>
            ),
        };
      })}
      value={value}
      onValueChange={onValueChange}
    />
  );
}
