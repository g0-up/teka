---
title: Lập plan phân trang mọi bảng trong apps/web
date: 2026-12-13
summary: "Plan 6 phase: pager chung 20/50/100, lọc id cho API, ô chọn tìm kiếm phía server; audit bị loại khỏi phạm vi khi validate"
---

# Lập plan phân trang mọi bảng trong apps/web

## Chuyện gì đã xảy ra
Từ brainstorm `plans/reports/261213-2025-brainstorm-table-pagination.md` đã lập plan
`plans/261213-1338-table-pagination/` gồm 6 phase:
1. API thêm `ids` (students) và `student_ids` (enrollments) để join đúng các dòng của trang đang hiện.
2. `HvPagination` (chỉ offset, luôn hiển thị), `usePageParams`, `paginateLocal`, chuyển `useSearch` sang `lib/hooks`.
3. Các bảng catalog đang bị cắt ở 100 dòng.
4. Học sinh và liên hệ bỏ "Xem thêm".
5. Duyệt hóa đơn, lỗi import, hàng chờ giáo án.
6. Ô chọn tìm kiếm phía server (`HvSelect` thêm chế độ server-search) và list picker có phân trang.

## Quyết định khi validate
- Không động vào trang audit và API audit, nên bỏ tham số `limit` và chế độ cursor của pager.
- Pager luôn hiển thị, kể cả khi chỉ có một trang.
- Số đếm hàng chờ giáo án lấy toàn trung tâm từ `/teaching/review-queue`. Câu chữ đổi thành "Còn N giáo án chờ duyệt" vì endpoint đếm mọi buổi chứ không riêng buổi tới (đã đối chiếu `teaching/repository.go:180-202`).
- Gộp các dropdown đang bị cắt vào plan này thành phase 6.

## Phát hiện
- `collections-page.tsx:61` gọi `useClassesList` mà không truyền `per_page`, nên ô chọn lớp ở trang Thu học phí hiện chỉ có 20 lớp.
- Không e2e spec nào bấm "Xem thêm".

## Bước tiếp theo
- `/ak-cook plans/261213-1338-table-pagination/plan.md`.
- Trước phase 6: xác nhận `GET /classes/:id` áp cùng phạm vi giáo viên như endpoint list.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
