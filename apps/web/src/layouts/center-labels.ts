/**
 * Drops the generic "Trung tâm" prefix so "Trung tâm Ánh Sao" reads "Ánh Sao"
 * — the distinctive part of the name, not the boilerplate. A name that is
 * only the prefix falls back to itself.
 */
export function shortCenterName(name: string): string {
  return name.replace(/^trung tâm\s+/i, "").trim() || name.trim();
}

/** The caller's role in the center, as the shell labels it. */
export function memberRoleLabel(isOwner: boolean): string {
  return isOwner ? "Chủ trung tâm" : "Giáo viên";
}
