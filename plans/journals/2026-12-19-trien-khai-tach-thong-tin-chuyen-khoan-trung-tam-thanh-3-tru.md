---
title: Triển khai tách thông tin chuyển khoản trung tâm thành 3 trường
date: 2026-12-19
summary: "Ngân hàng (BIN), số TK, chủ TK trên centers; bỏ section ngân hàng ở Hồ sơ; dòng chuyển khoản thông báo đợt dựng từ 3 trường"
---

# Triển khai tách thông tin chuyển khoản trung tâm thành 3 trường

## What happened
Làm plan `plans/261219-1412-center-transfer-account-fields` trên worktree riêng từ master
(nhánh `feat/center-transfer-account-fields`). Migration 000050 bỏ cột `transfer_info`, thêm 3 cột
(BIN, số TK, chủ TK). API kiểm tra theo bộ 3, danh sách ngân hàng Go tĩnh (owner-only). Thông báo
đợt in `Chuyển khoản: <NH> · STK <số> · <Chủ TK>, nội dung …`. Web: dialog chọn ngân hàng bằng
HvSelect. Trang Hồ sơ bỏ card ngân hàng.

## Problems and fixes
- Audit metadata là map phẳng nên khoá `before_*`/`after_*` thay cho object lồng nhau.
- Review: chặn ký tự điều khiển và U+2028/2029 trong tên chủ TK (API + web); test migration
  chuyển sang `m.Migrate(4)` để không lệ thuộc số migration sau; bỏ `maxLength` để không cắt
  im lặng.
- Kiểm tra thủ công trên stack tách biệt: chân dialog bị xuống dòng, rút nút xoá thành "Xoá"
  (accessible name giữ đầy đủ). Chụp lại ảnh docsites bằng Playwright headless 1440×900.
- Chạy API cả bộ trong lúc sửa service.go làm 3 package build fail; chạy lại thì xanh.

## Decision
Giữ nút xoá không cần xác nhận (có audit, nhập lại được). Lỗi field từ server giữ tiếng Anh như
phần còn lại của app.

## Next steps
- Merge/deploy 000049 (schedule links) trước 000050.
- Chưa kiểm tra dialog ở độ rộng mobile.
- Chốt câu chữ dòng chuyển khoản; plan QR sau dùng BIN đã lưu.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
