---
title: "Lập kế hoạch tổ chức lại menu thanh bên, đưa danh mục ra khỏi trang lớn"
date: 2026-12-29
summary: "Đã chốt menu 22 mục trong 6 nhóm và viết plan 5 phase; chưa triển khai, chưa chạy test, chưa commit."
---

# Lập kế hoạch tổ chức lại menu thanh bên, đưa danh mục ra khỏi trang lớn

## Việc đã làm

- Người dùng thấy nhiều danh mục nằm chìm trong các trang lớn và muốn tách chúng thành mục menu riêng. Menu hai cấp (nhóm, mục) được giữ.
- Rà code tìm được tám danh mục bị giấu: ba tab của Kho học liệu, tab Người liên hệ của trang Học sinh, và bốn thẻ trong Cài đặt trung tâm (khoản thu khác, lý do hoàn tiền, tài khoản nhận chuyển khoản cùng hạn đóng và mẫu tin nhóm Zalo, thành viên cùng lời mời).
- Báo cáo brainstorm: `plans/reports/261229-1626-brainstorm-sidebar-catalog-menu-reorg.md`.
- Plan: `plans/261229-0931-sidebar-catalog-menu-reorg/` gồm 5 phase, 44 việc, `ak plan validate` báo hợp lệ.

## Quyết định

- Danh mục đặt trong nhóm nghiệp vụ dùng nó, không gom vào một nhóm hay một trang "Cấu hình & danh mục".
- Phụ huynh thành trang riêng ở `/contacts`. Điều này đảo quyết định trang Học sinh hợp nhất ngày 2026-09-29, người dùng nói rõ "tách".
- Kho học liệu thành ba mục: Chương trình mẫu, Ngân hàng nội dung, Ngân hàng bài tập.
- `/center` thành Nhân sự. Hai trang mới chỉ chủ trung tâm mở được: `/billing-catalog` (Danh mục thu) và `/billing-settings` (Cấu hình học phí). Đường dẫn đặt ở cấp gốc để không nằm cạnh route động `/billing/:periodId`.
- Mục Nhân sự chỉ hiện với chủ trung tâm; route vẫn mở cho thành viên. Đây là điểm plan tự quyết, cần người dùng xác nhận.
- Dòng thanh bên thu từ 40px xuống 32px. Ước tính 22 mục cao khoảng 906px so với 914px của 17 mục hôm nay; con số thật sẽ đo ở phase 5.
- Đăng ký mobile chuyển từ hai danh sách nhãn và tiền tố sang cờ khai báo ngay trên mục.
- Môn học, cấp độ, phòng học, nhãn vẫn là ô nhập tự do (người dùng: chưa cần).

## Điều đáng nhớ

- Mỗi phase thêm mục menu cùng lúc với trang mà mục đó mở, để không commit nào có mục trỏ vào trang chưa có.
- Việc nặng nhất không nằm ở code: khoảng 80 ảnh trong `docsites/images/` chụp cả cửa sổ 1440x900 nên đều lộ thanh bên cũ, và repo không có script chụp.
- `ak plan create` đặt tên thư mục theo giờ `0931` dù báo cáo mang giờ `1626`; giữ nguyên tên CLI tạo.

## Việc tiếp theo

- Chờ người dùng chọn: triển khai bằng `/ak-cook`, rà lại plan, hay sửa.
- Hai câu hỏi còn mở: dải biểu tượng trên máy tính bảng (22 biểu tượng, vốn đã cuộn), và cách gọi "người liên hệ" trong trang khi menu ghi "Phụ huynh".

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
