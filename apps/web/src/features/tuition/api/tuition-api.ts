import { z } from "zod";

import { apiClient } from "@/lib/api/client";
import { parseData } from "@/lib/api/envelope";

import {
  classTuitionSchema,
  tuitionPreviewSchema,
  type ClassTuitionPreviewParams,
  type DraftTuitionPreviewInput,
  type TuitionPreview,
  type UpdateClassTuitionInput,
} from "../schemas/tuition-schemas";

/**
 * The part of the `ClassResponse` the tuition save answers with that this
 * feature reads. The full class shape belongs to `roster`, whose cache the
 * save invalidates.
 */
const savedClassTuitionSchema = z.object({
  id: z.string(),
  name: z.string(),
  default_unit_price: z.number().int(),
  tuition: classTuitionSchema,
});

export type SavedClassTuition = z.infer<typeof savedClassTuitionSchema>;

/** `PUT /classes/:id/tuition` — owner only; creates no cycle and no invoice. */
export async function updateClassTuition(
  classId: string,
  input: UpdateClassTuitionInput,
): Promise<SavedClassTuition> {
  const response = await apiClient.put(`/classes/${classId}/tuition`, input);
  return parseData(savedClassTuitionSchema, response.data);
}

/** `GET /classes/:id/tuition-preview` — the next cycle of a stored class under the given values. */
export async function getClassTuitionPreview(
  classId: string,
  params: ClassTuitionPreviewParams,
): Promise<TuitionPreview> {
  const response = await apiClient.get(`/classes/${classId}/tuition-preview`, { params });
  return parseData(tuitionPreviewSchema, response.data);
}

/** `POST /classes/tuition-preview` — the first cycle of a class the create form describes. */
export async function previewDraftTuition(
  input: DraftTuitionPreviewInput,
): Promise<TuitionPreview> {
  const response = await apiClient.post("/classes/tuition-preview", input);
  return parseData(tuitionPreviewSchema, response.data);
}
