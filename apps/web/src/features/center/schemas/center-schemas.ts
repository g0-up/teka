import { z } from "zod";

/** `centers.MemberResponse` (`apps/api/internal/features/centers/dto.go`). */
export const centerMemberSchema = z.object({
  id: z.string(),
  full_name: z.string(),
  phone: z.string(),
  is_owner: z.boolean(),
});

export type CenterMember = z.infer<typeof centerMemberSchema>;

/** `centers.TransferAccountResponse` — `bank_name` is the bank's short name. */
export const transferAccountSchema = z.object({
  bank_bin: z.string(),
  bank_name: z.string(),
  account_number: z.string(),
  account_holder: z.string(),
});

export type TransferAccount = z.infer<typeof transferAccountSchema>;

/**
 * `center.is_owner` is the caller's role in this center, not a property of
 * the center itself — the whole page role-gates on it.
 */
export const centerSchema = z.object({
  id: z.string(),
  name: z.string(),
  is_owner: z.boolean(),
  // The owner-only account printed on tuition notices. Defaulted so an
  // older API still parses during rollout.
  transfer_account: transferAccountSchema.nullable().default(null),
  transfer_info_updated_at: z.string().nullable().default(null),
});

/**
 * `centers.MeResponse` — the owner's read model: the full center plus its
 * member roster.
 */
export const centerMeOwnerSchema = z.object({
  center: centerSchema,
  members: z.array(centerMemberSchema),
  // The caller's effective permission keys (role ∪ grants − denies; the
  // owner gets the full catalog). Defaulted so an older API still parses
  // during rollout.
  permissions: z.array(z.string()).default([]),
});

export type CenterMeOwner = z.infer<typeof centerMeOwnerSchema>;

/**
 * `centers.MemberMeResponse` — a non-owner's read model: the roster is
 * owner-only data, so a member sees only the center's name.
 */
export const centerMeMemberSchema = z.object({
  center_name: z.string(),
  // Same effective-permission array as the owner shape, for nav/page gating.
  permissions: z.array(z.string()).default([]),
});

export type CenterMeMember = z.infer<typeof centerMeMemberSchema>;

/**
 * `GET /centers/me` is role-shaped: the two response bodies share no
 * discriminant field, so callers narrow on `"members" in data` (present only
 * on the owner shape) rather than reading a role flag.
 */
export const centerMeSchema = z.union([centerMeOwnerSchema, centerMeMemberSchema]);

export type CenterMe = z.infer<typeof centerMeSchema>;

/**
 * `centers.DirectoryEntryResponse` (`GET /centers/me/members/directory`) —
 * the assignee-picker read model: no phone/email, only live (non-ended)
 * stints, gated on `members.list` rather than the owner-only roster.
 */
export const memberDirectoryEntrySchema = z.object({
  teacher_id: z.string(),
  display_name: z.string(),
  role_name: z.string().nullable(),
});

export type MemberDirectoryEntry = z.infer<typeof memberDirectoryEntrySchema>;

/** `centers.RenameRequest` — server caps at 255 (`binding:"max=255"`). */
export const renameCenterInputSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Vui lòng nhập tên trung tâm")
    .max(255, "Tên trung tâm tối đa 255 ký tự"),
});

export type RenameCenterInput = z.infer<typeof renameCenterInputSchema>;

/** `centers.MaxTransferAccountHolderLen` — the server counts characters, not bytes. */
export const TRANSFER_ACCOUNT_HOLDER_MAX_LENGTH = 80;

const ACCOUNT_NUMBER_PATTERN = /^[A-Za-z0-9]{4,30}$/;

/**
 * `centers.TransferAccountRequest` — the same rules as the server: spaces
 * leave the account number, the other fields are trimmed, three empty fields
 * clear the account, and otherwise every field is required. Errors land on
 * the field they concern.
 */
export const transferAccountInputSchema = z
  .object({
    bank_bin: z.string().trim(),
    account_number: z.string().transform((value) => value.replace(/\s+/g, "")),
    account_holder: z.string().trim(),
  })
  .superRefine((values, ctx) => {
    if (!values.bank_bin && !values.account_number && !values.account_holder) {
      return;
    }
    if (!values.bank_bin) {
      ctx.addIssue({ code: "custom", path: ["bank_bin"], message: "Chọn ngân hàng" });
    }
    if (!values.account_number) {
      ctx.addIssue({ code: "custom", path: ["account_number"], message: "Nhập số tài khoản" });
    } else if (!ACCOUNT_NUMBER_PATTERN.test(values.account_number)) {
      ctx.addIssue({
        code: "custom",
        path: ["account_number"],
        message: "Số tài khoản gồm 4–30 chữ hoặc số",
      });
    }
    if (!values.account_holder) {
      ctx.addIssue({ code: "custom", path: ["account_holder"], message: "Nhập tên chủ tài khoản" });
    } else if (/[\p{Cc}\u2028\u2029]/u.test(values.account_holder)) {
      ctx.addIssue({
        code: "custom",
        path: ["account_holder"],
        message: "Tên chủ tài khoản chỉ được nằm trên một dòng",
      });
    } else if (Array.from(values.account_holder).length > TRANSFER_ACCOUNT_HOLDER_MAX_LENGTH) {
      ctx.addIssue({
        code: "custom",
        path: ["account_holder"],
        message: `Tên chủ tài khoản tối đa ${TRANSFER_ACCOUNT_HOLDER_MAX_LENGTH} ký tự`,
      });
    }
  });

export type TransferAccountFormValues = z.input<typeof transferAccountInputSchema>;
export type TransferAccountInput = z.output<typeof transferAccountInputSchema>;

/** Three empty fields: the request that clears the account. */
export const CLEAR_TRANSFER_ACCOUNT: TransferAccountInput = {
  bank_bin: "",
  account_number: "",
  account_holder: "",
};

/** `centers.TransferInfoResponse` — `transfer_account` is `null` once cleared. */
export const transferInfoResponseSchema = z.object({
  transfer_account: transferAccountSchema.nullable(),
  transfer_info_updated_at: z.string().nullable(),
});

export type TransferInfo = z.infer<typeof transferInfoResponseSchema>;

/** `centers.BankResponse` — one entry of the built-in bank list. */
export const bankSchema = z.object({
  bin: z.string(),
  short_name: z.string(),
  name: z.string(),
});

export type Bank = z.infer<typeof bankSchema>;
