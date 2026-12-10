import { HvSegmented } from "@/components/hv";

/** The filter value that keeps every row; any other value matches `row.status`. */
const ALL_STATUSES = "all";

export interface StatusFilterOption<T extends string> {
  value: T;
  label: string;
}

export interface StatusFilterBarProps<T extends string> {
  options: readonly StatusFilterOption<T>[];
  value: T;
  onValueChange: (value: T) => void;
  /** Every loaded row, filtered or not; counts appear once the rows are in. */
  rows: readonly { status: string }[] | undefined;
}

/**
 * Single-select status filter for the course and path catalogs. Each option
 * carries how many loaded rows it would show, so the list loads once and
 * filters client-side.
 */
export function StatusFilterBar<T extends string>({
  options,
  value,
  onValueChange,
  rows,
}: StatusFilterBarProps<T>) {
  return (
    <HvSegmented
      aria-label="Lọc theo trạng thái"
      options={options.map((option) => ({
        value: option.value,
        label: rows ? (
          <>
            {option.label}{" "}
            <span className="tabular-nums">
              {option.value === ALL_STATUSES
                ? rows.length
                : rows.filter((row) => row.status === option.value).length}
            </span>
          </>
        ) : (
          option.label
        ),
      }))}
      value={value}
      onValueChange={onValueChange}
    />
  );
}
