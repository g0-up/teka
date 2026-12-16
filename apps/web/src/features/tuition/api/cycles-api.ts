import { z } from "zod";

import { apiClient } from "@/lib/api/client";
import { parseArray, parseData } from "@/lib/api/envelope";

import {
  classCyclesSchema,
  cycleDetailSchema,
  cycleDraftSchema,
  cycleInvoiceSchema,
  cycleSessionSchema,
  switchPreviewSchema,
  type ClassCycles,
  type CycleDetail,
  type CycleDraft,
  type CycleDraftParams,
  type CycleInvoice,
  type CycleSession,
  type CycleSessionsWindow,
  type OpenCycleInput,
  type SwitchPreview,
} from "../schemas/cycle-schemas";

const deletedSchema = z.object({ deleted: z.literal(true) });

/** `GET /classes/:id/cycles` — owner and `billing.view_all`; 404 to everyone else. */
export async function getClassCycles(classId: string): Promise<ClassCycles> {
  const response = await apiClient.get(`/classes/${classId}/cycles`);
  return parseData(classCyclesSchema, response.data);
}

/** `GET /billing-cycles/:id` — the cycle with its track, invoices and the enrollments it does not bill yet. */
export async function getCycle(cycleId: string): Promise<CycleDetail> {
  const response = await apiClient.get(`/billing-cycles/${cycleId}`);
  return parseData(cycleDetailSchema, response.data);
}

/** `GET /classes/:id/cycle-sessions` — every class reader; the window spans at most 400 days. */
export async function listCycleSessions(
  classId: string,
  window: CycleSessionsWindow,
): Promise<CycleSession[]> {
  const response = await apiClient.get(`/classes/${classId}/cycle-sessions`, { params: window });
  return parseArray(cycleSessionSchema, response.data);
}

/** `GET /classes/:id/cycles/draft` — owner only; a blocked open comes back as `status`, not an error. */
export async function getCycleDraft(
  classId: string,
  params: CycleDraftParams,
): Promise<CycleDraft> {
  const response = await apiClient.get(`/classes/${classId}/cycles/draft`, { params });
  return parseData(cycleDraftSchema, response.data);
}

/** `POST /classes/:id/cycles` — opens the first or the next cycle with one draft invoice per enrollment. */
export async function openCycle(classId: string, input: OpenCycleInput): Promise<CycleDetail> {
  const response = await apiClient.post(`/classes/${classId}/cycles`, input);
  return parseData(cycleDetailSchema, response.data);
}

/** `DELETE /billing-cycles/:id` — the latest cycle while nothing of it was issued or paid. */
export async function deleteCycle(cycleId: string): Promise<void> {
  const response = await apiClient.delete(`/billing-cycles/${cycleId}`);
  parseData(deletedSchema, response.data);
}

/** `POST /billing-cycles/:id/invoices` — the draft invoice of one enrollment; answers the existing one when there is. */
export async function createCycleInvoice(
  cycleId: string,
  enrollmentId: string,
): Promise<CycleInvoice> {
  const response = await apiClient.post(`/billing-cycles/${cycleId}/invoices`, {
    enrollment_id: enrollmentId,
  });
  return parseData(cycleInvoiceSchema, response.data);
}

/** `GET /classes/:id/tuition/switch-preview` — owner only. */
export async function getSwitchPreview(
  classId: string,
  defaultUnitPrice: number,
): Promise<SwitchPreview> {
  const response = await apiClient.get(`/classes/${classId}/tuition/switch-preview`, {
    params: { default_unit_price: defaultUnitPrice },
  });
  return parseData(switchPreviewSchema, response.data);
}
