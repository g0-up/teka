---
title: "Kết quả triển khai plan sửa các vấn đề từ review 50 commit"
date: 2026-12-08
plan: ../261207-1524-review-fix-program/plan.md
branch: fix/review-fix-program
---

# Kết quả triển khai plan review-fix-program

## Kết quả

Cả 6 phase đã có code trên branch `fix/review-fix-program`: 22 commit tính từ
`master`, chưa push. Phase 2–6 đã hoàn tất. Phase 1 còn chờ phía GitHub: CI trên
master chỉ xanh được sau khi người dùng push, và Security cần một lần
`workflow_dispatch`. Tiêu chí nghiệm thu đạt 11/12. Tiêu chí còn lại cũng là phần
phía GitHub đó.

## Kiểm chứng (chạy cục bộ)

| Hạng mục | Kết quả |
|---|---|
| API unit test (`go test ./...`) | Pass |
| API integration test (toàn bộ, chạy tuần tự) | Pass, coverage tổng 79,3% (ngưỡng 60%) |
| golangci-lint, scopelint | 0 issue, exit 0 |
| govulncheck | 0 lỗ hổng ảnh hưởng tới code |
| Image production API | Binary báo `go1.27.4` |
| trivy (HIGH, CRITICAL, bỏ qua lỗi chưa có bản vá) | api: 0, web: 0 |
| Web lint (kèm check vòng feature), format, typecheck, build | Pass, không có vòng |
| Web unit test | 125 file, 1196 test pass (3 skip) |
| E2e trên stack cô lập, 2 lần, mỗi lần seed mới | 118/118 pass cả hai lần. Mỗi lần khoảng 2,8 nghìn request: 0 lỗi 429, 0 lần thu hồi family token |

## Review độc lập

Không có lỗi critical hay high. Có 1 finding medium và 3 finding low. Cả 4 đều đã sửa,
mỗi finding một commit:

- Check vòng feature bỏ sót import tương đối và `import()` viết bằng template
  literal, còn import nằm trong comment lại bị tính thành cạnh. Check giờ đọc import
  bằng TypeScript pre-processor và resolve cả đường dẫn tương đối.
- Guard fragment SQL của trạng thái invoice nay chỉ nhận cột, số nguyên, `COALESCE` và
  `+`. Biểu thức trạng thái được bọc ngoặc.
- Test chặn bảng con của `class_sessions` nay kiểm theo cặp bảng–cột, không chỉ theo
  tên bảng.
- Comment của guard log CLI nay nói đúng phạm vi: guard chặn lỗi của operator, không
  chặn người dùng local cố ý thay symlink.

## Ghi chú môi trường

- Stack e2e cô lập (`-p teka-e2e`) chỉ chạy được khi postgres có
  `security_opt: apparmor=unconfined`, vì AppArmor của host chặn tín hiệu của gosu.
  Phần này dùng một file override nằm ngoài repo; repo không bị sửa.
- Không đụng container production.

## Việc người dùng cần làm

1. Push `fix/review-fix-program`, hoặc merge vào master rồi push.
2. Đóng issue #76 nếu CI xanh.
3. Chạy Security bằng `workflow_dispatch`.
4. Comment `@dependabot rebase` trên các PR dependabot đang mở.
5. Khi API CI và Web CI trên master đã xanh, chạy `make ci-gate` trước lần deploy kế
   tiếp. Sau đó đóng phase 1.

## Câu hỏi còn mở

- Mỗi lần chạy e2e có đúng 1 response 500. Nguyên nhân là client huỷ request
  (`context canceled`) nhưng API vẫn trả 500. Lỗi có từ trước và nằm ngoài phạm vi.
  Có nên map lỗi này sang 499 hoặc bỏ qua khi log không?
- Lệnh grep kiểm tra roster trong phase 5 vẫn khớp 2 import trong file test, một trong
  hai là import mà spec yêu cầu. Code ngoài test đã sạch. Có cần sửa lại lệnh kiểm tra
  không?
- Lockfile ở root repo chưa được audit. Hạng mục này nằm ngoài phạm vi theo plan.
