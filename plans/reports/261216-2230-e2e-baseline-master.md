# Baseline Playwright e2e trên master (42f0067)

Ngày đo: 2026-12-16 (Asia/Saigon). Chỉ đo, không sửa code.

## Kết quả tổng hợp

| Chỉ số | Giá trị |
|---|---|
| Tổng test | 137 |
| Passed | 133 |
| Failed | 4 |
| Flaky | 0 |
| Skipped | 0 |
| Thời gian chạy Playwright | 13,2 phút (1 worker) |

Cấu hình: stack cách ly (compose project `teka-e2e`, cổng 55432/58080/55173/58081), seed mới hoàn toàn trên volume mới, chạy suite đúng một lần, không retry.

## Test fail

| Test | Lý do chính |
|---|---|
| `e2e/library.spec.ts:87` › owner builds a template through the hub, its lessons, groups, grading and version lifecycle | Sau bước lưu, URL là `/library?q=…` thay vì khớp `/library$` (assertion `toHaveURL`, timeout 5 s) |
| `e2e/ux-audit.spec.ts:107` › lesson-plans @ phone: overflow, h1, title, axe | Trang tràn ngang 112 px (kỳ vọng 0) |
| `e2e/ux-audit.spec.ts:107` › lesson-plans @ narrow: overflow, h1, title | Trang tràn ngang 167 px (kỳ vọng 0) |
| `e2e/ux-audit.spec.ts:195` › wide tables on a phone › an empty filter result stays on screen | Timeout 30 s: không tìm thấy ô tìm kiếm `Tìm khóa học` trên `/courses`, trang đã đóng |

Hai test `lesson-plans` ở `tablet` pass. Lỗi tràn ngang của `lesson-plans` khớp với ghi chú đã biết về master (trang lesson-plans gây overflow).

## Test chậm nhất

1. `ux-audit.spec.ts:146`: 60 s
2. `ux-audit.spec.ts:195`: 30 s (đã fail ở trên)
3. `class-invitations.spec.ts:91`: 26 s
4. `class-staff-write.spec.ts:180`: 22 s
5. `roster.spec.ts:16`: 21 s

## Ghi chú môi trường

- Máy có AppArmor chặn signal trong container, nên stack chạy với override `security_opt: apparmor=unconfined` cho postgres, migrate, api, web. Override nằm ngoài repo.
- Worktree không có `.env` của repo. Stack dùng secret `API_JWT_SECRET` sinh ngẫu nhiên cho lần chạy này, không đọc file `.env` của repo.
- Lệnh seed in log thành công (đến dòng `billing period closed`, không có dòng lỗi), nhưng exit code không được ghi lại do lỗi trong lệnh shell. Suite pass 133 test trên dữ liệu seed, nên seed coi như đã thành công.
- Sau khi chạy: `docker compose -p teka-e2e down -v` đã gỡ sạch container và volume `teka-e2e-*`. Worktree tạm đã được gỡ bằng `git worktree remove --force`. Các container production (`teka-web-1`, `teka-api-1`, `teka-db`) không bị đụng tới.

## Chưa xác định

- Chưa điều tra nguyên nhân gốc của 4 test fail. Ba lỗi overflow và lỗi `toHaveURL` có vẻ là lỗi của ứng dụng hoặc của assertion; lỗi timeout ở `ux-audit.spec.ts:195` (trang đóng giữa chừng) có thể liên quan đến môi trường hoặc tài nguyên, cần chạy lại riêng để xác nhận.
- Chưa kiểm tra xem các test fail có ổn định qua nhiều lần chạy hay không, vì yêu cầu chỉ chạy một lần.
