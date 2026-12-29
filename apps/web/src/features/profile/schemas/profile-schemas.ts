import { z } from "zod";

/**
 * Only `full_name` persists — `PUT /me` carries full_name + timezone. Môn dạy
 * has no server column yet: it stays in the form so the Zalo-footer preview
 * updates live, but resets to empty on reload. The transfer account belongs to
 * the center and is edited on the Cấu hình học phí page.
 */
export const profileFormSchema = z.object({
  full_name: z
    .string()
    .min(1, "Vui lòng nhập tên hiển thị")
    .max(100, "Tên hiển thị tối đa 100 ký tự"),
  subject: z.string(),
});

export type ProfileFormInput = z.infer<typeof profileFormSchema>;
