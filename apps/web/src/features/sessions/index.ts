// Public surface of the sessions feature: the class-session data layer
// (schema, fetchers, key factory, read hooks) that roster, attendance,
// teaching and the dashboard all read. It has no pages; attendance owns the
// screens and the attendance-sheet writes built on top of it.
export { sessionsKeys } from "./hooks/sessions-keys";
export { useSession, useSessionsList } from "./hooks/use-sessions";

// Raw fetcher for consumers that need a dynamic number of queries
// (`useQueries`), which a fixed hook call cannot express.
export { listClassSessions } from "./api/sessions-api";

export { sessionSchema } from "./schemas/sessions-schemas";
export type { AttendanceSummary, Session } from "./schemas/sessions-schemas";
