// Public surface of the attendance feature. Other features import ONLY from
// here; routes.tsx stays a separate entry so the router can mount pages
// without pulling them into every consumer's chunk. Session reads (list,
// detail, key factory) live in `@/features/sessions`.
export { useSessionRoster } from "./hooks/use-attendance";

// Raw fetcher for consumers that need a dynamic number of queries
// (`useQueries`), which a fixed hook call cannot express.
export { getSessionRoster } from "./api/attendance-api";

export { attendanceRowSchema, attendanceResponseSchema } from "./schemas/attendance-schemas";
export type { AttendanceRow, AttendanceResponse } from "./schemas/attendance-schemas";
