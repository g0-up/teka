// Public surface of the sessions feature: the class-session data layer
// (schema, fetchers, key factory, read hooks) that roster, attendance,
// teaching and the dashboard all read, plus cancelling a session, which both
// the attendance sheet and the class page offer. It has no pages; attendance
// owns the screens and the attendance-sheet writes built on top of it.
export { sessionsKeys } from "./hooks/sessions-keys";
export { useSession, useSessionsList } from "./hooks/use-sessions";
export { useCancelSession } from "./hooks/use-cancel-session";
export type { CancelSessionTarget } from "./hooks/use-cancel-session";
export { CancelSessionDialog } from "./components/cancel-session-dialog";
export type { CancelSessionDialogProps } from "./components/cancel-session-dialog";

// Raw fetcher for consumers that need a dynamic number of queries
// (`useQueries`), which a fixed hook call cannot express.
export { listClassSessions } from "./api/sessions-api";

export { cancelSessionInputSchema, sessionSchema } from "./schemas/sessions-schemas";
export type { AttendanceSummary, CancelSessionInput, Session } from "./schemas/sessions-schemas";
