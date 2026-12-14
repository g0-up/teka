---
title: Lập plan nới lỏng nhập danh sách lớp từ Excel
date: 2026-12-11
summary: "Plan 5 phase: dữ liệu từ dòng 2, giáo viên giữ chỗ, SĐT phụ huynh tuỳ chọn, chủ TT mở kỳ học phí thay"
---

# Lập plan nới lỏng nhập danh sách lớp từ Excel

## What happened
Import Excel danh sách lớp trên production trả 422 với một workbook thật. Có bốn nguyên nhân:
- dòng 2 bị bỏ qua vì bị coi là dòng ví dụ;
- ô "Thứ" chứa nhiều ngày;
- SĐT giáo viên chưa là thành viên trung tâm;
- một SĐT phụ huynh dùng chung cho khoảng 100 tên, bị che sau giới hạn 100 lỗi.

Plan: `plans/261211-1518-roster-import-relaxed-phones/` (5 phase).

## Red team
- Blocker: khi kích hoạt tài khoản giữ chỗ, nếu gọi `OpenMembership` thì CTE `staff_closed` đóng mọi stint `class_staff`. Giáo viên sẽ mất quyền ghi vào lớp của chính mình. Sửa: chỉ đổi status tại chỗ và tạo membership trước `applyClass`.
- Blocker: `Contact.Phone string` khiến GORM ghi `''`, nên phụ huynh không SĐT thứ hai vi phạm `uq_contacts_phone`. Sửa: dùng `*string` và thêm CHECK `phone <> ''`.
- GORM đọc NULL vào `string` thành `""` mà không báo lỗi. Rollback và danh sách reader trong plan ban đầu đã sai về điểm này.

## Decision
- Tài khoản giữ chỗ chiếm SĐT trên toàn hệ thống. Người dùng chọn phương án này, trái với khuyến nghị.
- Phụ huynh không SĐT không bao giờ bị gộp: mỗi học sinh một contact.
- Chủ trung tâm được mở kỳ học phí cho giáo viên giữ chỗ (thêm Phase 4).
- Người dùng tự sửa cột SĐT phụ huynh trong file của họ.

## Next steps
Chưa sửa code. Chờ người dùng chọn triển khai (/ak-cook) hoặc sửa plan.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
