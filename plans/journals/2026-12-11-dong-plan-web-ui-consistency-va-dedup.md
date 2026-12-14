---
title: Đóng plan web UI consistency và dedup
date: 2026-12-11
summary: "12/12 phase trên refactor/web-ui-consistency; e2e 136/136, vitest 1386 pass; review không có Critical/High"
---

# Đóng plan web UI consistency và dedup

## What happened
- Chạy hết 12 phase của plan `261210-1650-web-ui-consistency-dedup` trên nhánh `refactor/web-ui-consistency`. Toàn bộ code nằm trong `apps/web`, kèm `docs/frontend-guidelines.md`.
- Gom UI về hv kit, dedup các helper, chuẩn hoá chữ hiển thị và thang chữ/radius về token, xoá 5 component chết, khoá theme sáng.
- Các file đã gộp giảm từ 4541 xuống 3886 dòng.
- Kiểm chứng:
  - typecheck, lint và format đều xanh.
  - vitest: 146 file, 1386 test.
  - e2e toàn bộ trên stack cô lập `teka-e2e`: 136/136.
  - So ảnh với baseline không thấy mất nội dung.
- Review toàn nhánh không có lỗi Critical hay High. Đã sửa 3 mục Medium/Low.

## Lessons
- Guard lint cho cỡ chữ ban đầu chỉ bắt `text-[Npx]`. Nó cần bắt thêm `text-[length:Npx]`, rem, em và cả thư mục `src/components/shared`, nếu không tác giả sau sẽ tái tạo đúng vấn đề vừa dọn.
- Test khi OS ở dark mode mà chỉ so màu lúc tĩnh thì vẫn pass dù đã bỏ `@custom-variant dark`. Lý do là các `dark:` của shadcn chỉ áp lên hover, focus và checked. Phải đếm rule `prefers-color-scheme: dark` trong CSS đã nạp thì mới bắt được hồi quy: thử bỏ thì 2/2 fail, khôi phục thì 2/2 pass.
- Tailwind `text-*` đọc biến `:root` của dự án (`text-xs` ra 13px). `rounded-*` thì không, vì `@theme inline` đã nướng sẵn `calc(var(--radius) * …)` nên `rounded-xl` ra 28px. Đã kiểm chứng trên CSS build. Một nửa kết luận của reviewer ở điểm này sai.
- Vòng chờ `while pgrep -f <script>` khớp với chính command line của nó, nên treo khoảng 2 giờ dù e2e đã xong. Luôn dùng cờ chạy nền của harness, không tự viết vòng chờ.

## Decision
- Mọi tiêu đề card/section dùng `--text-md` (17px), kể cả chỗ trước đây là 19px. Quyết định này đã ghi trong guideline.
- Thêm token `--radius-control` (14px) để HvSelect và các ô nhập khớp với `Input` sinh từ shadcn.

## Next steps
- Chờ người dùng duyệt việc push nhánh và mở PR.
- Follow-up:
  - Chụp lại ảnh docsites, vì chỗ chọn lớp giờ là select.
  - Sửa chuỗi quyền Hủy/Xóa ở phía API.
  - Xem `score-table-modal` ở 320px.
  - Giảm các test `findBy*` dễ flake khi máy tải nặng.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
