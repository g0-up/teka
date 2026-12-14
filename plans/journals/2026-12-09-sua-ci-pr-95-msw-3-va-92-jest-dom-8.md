---
title: "Sửa CI PR #95 (msw 3) và #92 (jest-dom 8)"
date: 2026-12-09
summary: "msw 3 đi qua XHR thật của jsdom: CORS preflight, response trễ một macrotask; jest-dom 8 thu hẹp kiểu matcher"
---

# Sửa CI PR #95 (msw 3) và #92 (jest-dom 8)

## Chuyện gì xảy ra
- PR #95 (msw 2.15 → 3.0.9): 67/125 file test fail trên CI.
- PR #92 (jest-dom 7 → 8): sau khi rebase lên vitest 5, job test xanh nhưng lint còn 1 lỗi `no-unsafe-argument`.

## Nguyên nhân (#95)
- msw 3 không còn thay `XMLHttpRequest`. Nó chặn request ở tầng `http` của Node, bên dưới XHR thật của jsdom. jsdom vì thế áp CORS: trang ở `localhost:3000` gọi API ở `localhost:8080`, nên mọi request ghi đều kéo theo một preflight `OPTIONS` không có mock. Điều này được chứng minh bằng một probe XHR: chỉ thấy `OPTIONS`, status 0.
- `onUnhandledRequest` đổi tên thành `onUnhandledFrame`. Tên cũ bị bỏ qua và mặc định là warn, nên lỗi bị che đi.
- Response về muộn hơn một macrotask, kéo theo ba vấn đề:
  - Request PUT do draft flush khi unmount trong `cleanup()` cập nhật store của test sau, vì nó tới sau `beforeEach` reset store.
  - Hai assertion đồng bộ không còn khớp.
  - Vài flow nhiều bước vượt ngưỡng 5 giây khi chạy coverage song song. Mốc đo: với msw 2 các flow này đã mất 3,7 và 2,5 giây; msw 3 cộng thêm khoảng 10–15%.

## Sửa
- #95, commit 744cfb2:
  - `environmentOptions.jsdom.url` trùng origin với API.
  - `onUnhandledFrame: "error"`.
  - `afterEach` đợi các request in-flight xong, dựa trên `request:start`/`request:end` và `setTimeout` thật được giữ lại, có giới hạn 1 giây.
  - Dùng `findByText`/`waitFor` cho hai assertion.
  - `testTimeout: 15_000`.
- #92, commit 1b79c7f: `toHaveAccessibleName(/regex/)` thay cho `expect.stringMatching`.
- Kết quả: coverage local xanh 2 lần liên tiếp (125 file, 1215 test); CI lint và test của cả hai PR đều pass.

## Bước tiếp
- Merge #92 và #95.
- Khi viết test mới, tránh assertion đồng bộ ngay sau render vì response của msw 3 không về trong cùng tick.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
