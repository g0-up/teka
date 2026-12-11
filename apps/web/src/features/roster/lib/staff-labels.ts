import type { InvitableStaffRoleKey } from "../schemas/roster-schemas";

/** The primary-teacher role: changing it is a handoff, never a plain assign/remove. */
export const STAFF_ROLE_GIAO_VIEN = "giao_vien";

/** Display name of each class staff role. */
export const ROLE_LABELS: Record<InvitableStaffRoleKey, string> = {
  giao_vien: "Giáo viên",
  hoc_vu: "Học vụ",
  tro_giang: "Trợ giảng",
};
