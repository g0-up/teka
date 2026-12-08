---
phase: 6
title: "Helper an toàn chung cho CLI"
status: completed
priority: P3
effort: "0.75d"
dependencies: [1, 2]
---

# Phase 6: Helper an toàn chung cho CLI

## Tổng quan

Có hai lệnh dùng để ghi dữ liệu production:

- `reconcile-sessions` (`cli/reconcile_sessions.go`)
- `rebuild-allocations` (`cli/rebuild_allocations.go`)

Hai file chép của nhau khoảng 7 cặp helper an toàn. Sau khi bỏ khác biệt về tên hàm,
khối khoảng 80 dòng (`:392-470` và `:327-405`) chỉ còn khác nhau 26 dòng. Test của các
helper này cũng bị chép thành hai bản.

| reconcile_sessions.go | rebuild_allocations.go | Vai trò |
|---|---|---|
| `parseCenterIDs` | `parseRebuildCenters` | Parse và khử trùng lặp `--center`, giữ thứ tự |
| `checkReconcileForce` | `checkRebuildForce` | `--apply` trên production thì bắt buộc có `--force` |
| `openChangeLog` | `openRebuildLog` | Mở log bằng `O_EXCL`, quyền 0600, từ chối nếu file nằm trong git checkout |
| `enclosingCheckout` | `insideGitCheckout` | Tìm git checkout chứa một thư mục |
| `describeTarget` | `databaseTarget` | Mô tả DB đích để in ra trước khi ghi |
| `reportWriter.printf` | `rebuildReport.printf` | Writer báo cáo, giữ lại lỗi ghi đầu tiên |
| `resolveCenterOwner` | `resolveRebuildOwner` | Lấy scope owner của center |

Đây là các guard bảo vệ dữ liệu production. Hai bản có thể lệch nhau: một bản được
sửa còn bản kia không. Rủi ro này lớn hơn chi phí gom chúng lại.

## Yêu cầu

- Giữ nguyên hành vi và thông báo lỗi mà operator nhìn thấy. Nếu hai bản đang có
  message khác nhau, giữ message của từng lệnh bằng tham số, hoặc thống nhất và ghi
  lại trong commit.
- Không đổi flag hay cách đặt tên file log.
- Phần riêng của từng lệnh vẫn ở file của lệnh đó: `writeChangeLog`,
  `writeRebuildLog`, logic run và kiểu deps.
- `reconcile-sessions` được giữ lại (chốt ở bước validate), nên cả hai lệnh cùng dùng
  helper chung.
- Guard "log không được nằm trong git checkout" phải chịu được symlink. Hiện
  `openChangeLog` (`reconcile_sessions.go:423-452`) và `openRebuildLog`
  (`rebuild_allocations.go:358-389`) chỉ gọi `filepath.Abs` rồi
  `enclosingCheckout(filepath.Dir(abs))`. Một thư mục symlink nằm ngoài nhưng trỏ vào
  trong checkout sẽ lọt qua. Đây là thay đổi hành vi duy nhất của phase, theo hướng
  chặt hơn.

## Các bước

1. Đọc song song hai khối helper. Lập bảng khác biệt thật, tức những chỗ khác ngoài tên.
2. Tạo `cli/operator.go` chứa các helper dùng chung. **Giữ tên đang có** của bản trong
   `reconcile_sessions.go`, vì các tên đó vốn đã trung tính:
   - `parseCenterIDs`
   - `openChangeLog`
   - `enclosingCheckout`
   - `describeTarget`
   - kiểu `reportWriter` có `printf`
   - `resolveCenterOwner` (nếu hai deps có chung interface owner)
   - Ngoại lệ duy nhất là guard `--force`: cả `checkReconcileForce` lẫn
     `checkRebuildForce` đều mang tên lệnh, nên đặt tên chung là `checkProductionForce`.
3. **Guard symlink.** Trong `openChangeLog`, trước khi gọi `enclosingCheckout`:
   - `filepath.EvalSymlinks(filepath.Dir(abs))` để lấy thư mục thật. Lỗi thì từ chối,
     không bỏ qua.
   - Đường dẫn cuối không cần resolve: mở bằng `O_CREATE|O_EXCL`, nên nếu nó là một
     symlink có sẵn thì `open` đã fail.
   - Test: tạo một git checkout giả trong `t.TempDir()`, một symlink ở ngoài trỏ vào
     trong đó, gọi `openChangeLog` với `--log` qua symlink. Kỳ vọng bị từ chối.
4. Chuyển cả hai lệnh sang dùng helper chung, rồi xoá các bản cũ.
5. Gộp test:
   - Tạo `cli/operator_test.go` chứa các test `Parse…Deduplicates…`, `Check…Force…`,
     `Open…Private…`, `…KeepsTheFirstWriteError` và test symlink ở bước 3.
   - Mỗi lệnh chỉ giữ test cho phần riêng của nó: flag và `--force` ở mức cobra
     command, `write…Log`.
   - Hai fake `memLog` và `rebuildMemLog`: gộp thành một nếu chỉ khác tên.
6. Hai test cấp command (`…RefusesProductionApplyWithoutForce`,
   `…RejectsBadFlagsBeforeConnecting`) giữ nguyên ở từng lệnh. Chúng chứng minh mỗi
   lệnh thật sự có gọi guard.
   - Thêm cho mỗi lệnh một test cấp command: `--log` trỏ vào trong một git checkout
     thì lệnh từ chối trước khi kết nối DB.

## File sẽ sửa

- Mới: `apps/api/internal/cli/operator.go`, `apps/api/internal/cli/operator_test.go`
- `apps/api/internal/cli/reconcile_sessions.go`, `reconcile_sessions_test.go`
- `apps/api/internal/cli/rebuild_allocations.go`, `rebuild_allocations_test.go`

## Kiểm tra

```bash
cd apps/api && go test ./internal/cli/... -v
go test -tags=integration -p 1 ./internal/cli/... -run 'ReconcileSessions|RebuildAllocations'
golangci-lint run ./internal/cli/...
# Chạy jscpd lại cho apps/api/internal/cli: không còn clone giữa hai file
```

## Rủi ro

| Rủi ro | Giảm thiểu |
|---|---|
| Thống nhất message làm hỏng script của operator đang grep output | Giữ nguyên message, hoặc ghi rõ thay đổi trong commit. Ở thời điểm 2026-12, operator là chính người dùng. |
| Guard bị bỏ sót ở một lệnh sau refactor | Các test cấp command ở bước 6 giữ nguyên và phải pass. |
| `EvalSymlinks` từ chối một đường dẫn log hợp lệ (ví dụ thư mục chưa tồn tại) | Hành vi hiện tại cũng đòi thư mục cha tồn tại để mở file. Ghi message lỗi rõ ràng. |

## Rollback

Revert commit.
