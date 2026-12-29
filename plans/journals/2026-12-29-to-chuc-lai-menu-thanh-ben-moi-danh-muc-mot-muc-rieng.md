---
title: "Tổ chức lại menu thanh bên, mỗi danh mục một mục riêng"
date: 2026-12-29
summary: "Menu 22 mục trong 6 nhóm; tách trang Phụ huynh, ba trang Học liệu và hai trang Tài chính; còn 5 lỗi e2e không do thay đổi này"
---

# Tổ chức lại menu thanh bên, mỗi danh mục một mục riêng

## What happened

Thanh bên của web chuyển sang 22 mục trong 6 nhóm, khai báo tại một chỗ trong `useNav()`; thanh dưới và tấm "Thêm" trên mobile lấy từ cùng khai báo đó. Phụ huynh tách khỏi trang Học sinh sang `/contacts`. Kho học liệu thành ba mục. Trang trung tâm chỉ còn nhân sự; danh mục thu và cấu hình học phí có trang riêng, chỉ chủ trung tâm mở được. Không đổi API, quyền hay schema.

Menu của chủ trung tâm cao 906px (trước là 919px) dù thêm 5 mục, nhờ hàng 32px.

## Decision

- Plan yêu cầu giữ breadcrumb dự phòng "Đào tạo / Học sinh" cho `/contacts/:id`. Review cho thấy trường hợp này không xảy ra, vì trang chi tiết chuyển hướng mọi người không có quyền xem Phụ huynh. Đã bỏ.
- Nút quay lại ở trang chi tiết phụ huynh ghi "Quay lại", vì nó cũng có thể đưa về trang Học sinh.
- Ảnh trong docsites chụp lại từ dữ liệu mẫu, không dùng tài khoản thật.

## Lessons

- So từng lỗi e2e với HEAD chưa sửa mới biết lỗi nào có sẵn. Ba nhóm lỗi tái hiện trên HEAD: tràn ngang ở giáo án, tương phản ở lịch công khai, và ô tìm kiếm ghi `q` trở lại sau khi bấm menu.
- Lọc spec bằng `audit.spec` khớp luôn `ux-audit.spec`, làm lượt chạy dài hơn dự kiến.

## Next steps

- Quyết định có sửa các lỗi e2e có sẵn trong việc riêng hay không, rồi đóng phase 5.
- Xem lại cảnh báo tổng tiền khi hai anh chị em chung phụ huynh trong cùng một đợt thu.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
