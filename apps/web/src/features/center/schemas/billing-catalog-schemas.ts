import { z } from "zod";

/** The two center-level lists the owner keeps for cycle invoices and refunds. */
export const catalogKindSchema = z.enum(["other_charge", "refund_reason"]);

export type CatalogKind = z.infer<typeof catalogKindSchema>;

/** Server cap on an item name, counted after trimming (`billing.CatalogNameMaxLen`). */
export const CATALOG_NAME_MAX_LENGTH = 100;

/**
 * `billing.CatalogItemResponse` (`GET /billing-catalog`). `default_amount`
 * is whole đồng for an other charge and null for a refund reason.
 */
export const catalogItemSchema = z.object({
  id: z.string(),
  kind: catalogKindSchema,
  name: z.string(),
  default_amount: z.number().int().nullable(),
  created_at: z.string(),
  updated_at: z.string(),
});

export type CatalogItem = z.infer<typeof catalogItemSchema>;

/** `billing.CreateCatalogItemRequest`. */
export interface CreateCatalogItemInput {
  kind: CatalogKind;
  name: string;
  default_amount: number | null;
}

/** `billing.UpdateCatalogItemRequest` — the kind is fixed at creation. */
export interface UpdateCatalogItemInput {
  name: string;
  default_amount: number | null;
}

/**
 * The add/edit form. `default_amount` is 0 while empty (the `MoneyInput`
 * convention) and is only read for an other charge.
 */
export interface CatalogItemFormValues {
  name: string;
  default_amount: number;
}

/**
 * Mirrors the API's per-kind rules so the common mistakes never round-trip:
 * a non-blank name of at most 100 characters, and a default price above 0
 * for an other charge. A refund reason has no price.
 */
export function catalogItemFormSchema(kind: CatalogKind) {
  const isCharge = kind === "other_charge";
  return z
    .object({
      name: z
        .string()
        .trim()
        .min(1, isCharge ? "Vui lòng nhập tên khoản thu" : "Vui lòng nhập lý do")
        .max(CATALOG_NAME_MAX_LENGTH, `Tối đa ${CATALOG_NAME_MAX_LENGTH} ký tự`),
      default_amount: z.number().int(),
    })
    .superRefine((values, ctx) => {
      if (isCharge && !(values.default_amount > 0)) {
        ctx.addIssue({
          code: "custom",
          path: ["default_amount"],
          message: "Giá mặc định phải lớn hơn 0",
        });
      }
    });
}

/** The request body for either write: a refund reason always sends a null price. */
export function toCatalogItemPayload(
  kind: CatalogKind,
  values: CatalogItemFormValues,
): UpdateCatalogItemInput {
  return {
    name: values.name,
    default_amount: kind === "other_charge" ? values.default_amount : null,
  };
}
