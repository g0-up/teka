import {
  keepPreviousData,
  skipToken,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

import { useDebouncedValue } from "@/lib/hooks/use-debounced-value";
import { addDaysIso } from "@/lib/utils";

import {
  createCycleInvoice,
  deleteCycle,
  getClassCycles,
  getCycle,
  getCycleDraft,
  getSwitchPreview,
  listCycleSessions,
  openCycle,
} from "../api/cycles-api";
import { isCycleAlreadyOpen } from "../lib/cycle-errors";
import {
  MAX_CYCLE_SESSIONS_WINDOW_DAYS,
  type CycleDraftParams,
  type CycleSessionsWindow,
  type CycleSummary,
  type OpenCycleInput,
} from "../schemas/cycle-schemas";
import { PREVIEW_DEBOUNCE_MS, tuitionKeys } from "./use-tuition";

/**
 * A class's cycles with its flow step. `enabled` false for a viewer who may
 * not read cycle money: the API answers them 404, so nothing is asked.
 */
export function useClassCycles(classId: string, enabled: boolean) {
  return useQuery({
    queryKey: tuitionKeys.classCycles(classId),
    queryFn: enabled ? () => getClassCycles(classId) : skipToken,
  });
}

/** One cycle with its track, invoices and unbilled enrollments; null asks nothing. */
export function useCycleDetail(cycleId: string | null) {
  return useQuery({
    queryKey: tuitionKeys.cycleDetail(cycleId ?? ""),
    queryFn: cycleId ? () => getCycle(cycleId) : skipToken,
  });
}

/** The class calendar placed in its cycles over `window`; null asks nothing. */
export function useCycleSessions(classId: string, window: CycleSessionsWindow | null) {
  return useQuery({
    queryKey: window
      ? tuitionKeys.cycleSessions(classId, window)
      : [...tuitionKeys.cycles(), "sessions", classId],
    queryFn: window ? () => listCycleSessions(classId, window) : skipToken,
    placeholderData: keepPreviousData,
  });
}

/**
 * What opening the class's next cycle would create under `params`, settled
 * for the typing delay so each keystroke in the session count does not ask.
 * Null (dialog closed, or the count not valid) asks nothing.
 */
export function useCycleDraft(classId: string, params: CycleDraftParams | null) {
  const settled = useDebouncedValue(params, PREVIEW_DEBOUNCE_MS);
  return useQuery({
    queryKey: settled
      ? tuitionKeys.cycleDraft(classId, settled)
      : [...tuitionKeys.cycles(), "draft", classId],
    queryFn: settled ? () => getCycleDraft(classId, settled) : skipToken,
    placeholderData: keepPreviousData,
  });
}

/** What returning to per-session billing would do at `defaultUnitPrice`; null asks nothing. */
export function useSwitchPreview(classId: string, defaultUnitPrice: number | null) {
  return useQuery({
    queryKey: tuitionKeys.switchPreview(classId, defaultUnitPrice ?? 0),
    queryFn:
      defaultUnitPrice !== null ? () => getSwitchPreview(classId, defaultUnitPrice) : skipToken,
  });
}

function useInvalidateCycles() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: tuitionKeys.cycles() });
}

/**
 * Opens the first or the next cycle with its draft invoices. A refusal
 * because that cycle is already open (a second click, another tab) reloads
 * the cycles too, so the screen shows the cycle that won.
 */
export function useOpenCycle(classId: string) {
  const invalidate = useInvalidateCycles();
  return useMutation({
    mutationFn: (input: OpenCycleInput) => openCycle(classId, input),
    onSuccess: () => void invalidate(),
    onError: (error) => {
      if (isCycleAlreadyOpen(error)) void invalidate();
    },
  });
}

/** Deletes the latest cycle with its draft invoices. */
export function useDeleteCycle() {
  const invalidate = useInvalidateCycles();
  return useMutation({
    mutationFn: (cycleId: string) => deleteCycle(cycleId),
    onSuccess: () => void invalidate(),
  });
}

/** Creates the draft invoice of one enrollment in a cycle (or returns the one it has). */
export function useCreateCycleInvoice() {
  const invalidate = useInvalidateCycles();
  return useMutation({
    mutationFn: ({ cycleId, enrollmentId }: { cycleId: string; enrollmentId: string }) =>
      createCycleInvoice(cycleId, enrollmentId),
    onSuccess: () => void invalidate(),
  });
}

/** A fresh enrolment of a cycle class and the day it starts. */
export interface EnrolmentInvoiceInput {
  classId: string;
  enrollmentId: string;
  startedOn: string;
}

/** The cycle an enrolment was billed in and the first session it bills. */
export interface EnrolmentCycleTarget {
  cycle: CycleSummary;
  /** The first counted session on or after the start date. */
  date: string;
}

/**
 * After a student is enrolled in a cycle class, creates their draft invoice
 * in the cycle that holds their first session. Resolves to null when no
 * cycle holds it (the class has none yet, or the date is past the last
 * cycle): the next open bills the student then. Rejects when the invoice
 * call fails, so the caller can say the roster card offers the retry.
 */
export function useCreateEnrolmentInvoice() {
  const queryClient = useQueryClient();
  const invalidate = useInvalidateCycles();
  return useMutation({
    mutationFn: async ({
      classId,
      enrollmentId,
      startedOn,
    }: EnrolmentInvoiceInput): Promise<EnrolmentCycleTarget | null> => {
      const window: CycleSessionsWindow = {
        from: startedOn,
        to: addDaysIso(startedOn, MAX_CYCLE_SESSIONS_WINDOW_DAYS - 1),
      };
      const [cycles, sessions] = await Promise.all([
        queryClient.fetchQuery({
          queryKey: tuitionKeys.classCycles(classId),
          queryFn: () => getClassCycles(classId),
        }),
        queryClient.fetchQuery({
          queryKey: tuitionKeys.cycleSessions(classId, window),
          queryFn: () => listCycleSessions(classId, window),
        }),
      ]);
      const first = sessions.find(
        (session) => session.status !== "cancelled" && session.cycle_no !== null,
      );
      const cycle = first
        ? cycles.cycles.find((item) => !item.frozen && item.no === first.cycle_no)
        : undefined;
      if (!first || !cycle) return null;
      await createCycleInvoice(cycle.id, enrollmentId);
      return { cycle, date: first.date };
    },
    onSettled: () => void invalidate(),
  });
}
