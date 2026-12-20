# Code review: web cho thông báo học phí vào nhóm Zalo của lớp

Ngày: 2026-12-20 · Reviewer: code-reviewer (chỉ đọc, không sửa source)

## Phạm vi

- Mới: `apps/web/src/features/group-notice/` (api, schemas, hooks, lib, components, __tests__), `apps/web/src/lib/hooks/use-debounced-value.ts`
- Diff: `roster/components/class-info-tab.tsx`, `tuition/pages/class-tuition-tab.tsx`, `tuition/hooks/*` (đổi import), `center/pages/center-page.tsx`, `collections/components/{cycle-header,class-collection-group,period-mode-panel}.tsx`, `test/msw/handlers.ts`
- Đối chiếu với: `plans/261220-0343-class-zalo-group-tuition-notice/{plan.md,phase-05-*.md}`, Go `classgroups/*`, `groupnotice/{dto,handler,errors,send,template,service,catalog}.go`, `centers/{dto,handler}.go`, `zalo/service.go`, `zalo/protocol/groups.go`, `apps/api/docs/swagger.json`

## Đánh giá tổng quan

Contract nhìn chung khớp: các zod schema khớp field-by-field với Go DTO và swagger. Phía staff không nhận group_id. Invalidation sau bind, unbind, lưu mẫu và đặt ngày hạn đều đúng. Bảng copy lỗi phủ hết mã lỗi send của server. Typecheck pass, 50/50 test pass, lint không có lỗi mới.

Có hai lỗi nằm đúng ở chỗ feature cần chắc nhất là không gửi trùng vào nhóm:

1. Client bỏ cuộc sau 10s, trong khi server được thiết kế để chạy tới khoảng 28s.
2. Dialog đóng được khi đang gửi.

Cả hai đều dẫn tới việc owner bị báo "chưa gửi được" và dán tay trong khi server vẫn gửi xong.

## Critical

Không có.

## High

### H1. Gửi và tải danh sách nhóm bị cắt bởi timeout 10s của axios, ngắn hơn ngân sách của server

- **Vị trí:**
  - `apps/web/src/features/group-notice/api/group-notice-api.ts:149` (sendGroupNotice) và `:41` (listCandidateGroups) dùng `apiClient` mặc định.
  - `apps/web/src/lib/api/client.ts:15` đặt `timeout: 10_000`.
  - `lib/api/errors.ts:79` quy timeout về NETWORK_ERROR.
  - `lib/group-notice-copy.ts:214` xếp NETWORK_ERROR vào kind `retry` với copy "không kết nối được máy chủ".
- **Bằng chứng phía server:**
  - `groupnotice/send.go:46` có warmSessionBudget 5s.
  - `zalo/service.go:974,978` có preflight 5s và send 18s, tổng khoảng 28s, "under the server's 30s write timeout".
  - `send.go:50-52` ghi kết quả "detached from the request so a client that gave up cannot lose it".
  - Danh sách nhóm có `groupListBudget = 25s` (`zalo/service.go:767`).
  - Đã có tiền lệ: `zalo-api.ts:32` đặt `ZALO_MATCH_TIMEOUT_MS = 30_000`.
- **Kịch bản:**
  1. Session lạnh (khoảng 4s), cộng preflight và send chậm, tổng khoảng 12s.
  2. Ở giây thứ 10 client báo "Không kết nối được máy chủ", hiện "Sao chép" và "Đã gửi tay" (`group-notice-send-dialog.tsx:200`).
  3. Owner sao chép rồi dán vào nhóm.
  4. Vài giây sau server gửi thành công, nên phụ huynh nhận 2 tin.
  5. "Đã gửi tay" sau đó nhận SEND_IN_PROGRESS hoặc ALREADY_SENT, nhưng tin trùng đã nằm trong nhóm rồi.
- **Trường hợp danh sách nhóm:** tài khoản nhiều nhóm (listing có pacing) sẽ luôn hiện lỗi "không kết nối được" thay vì ZALO_GROUP_LIST_TIMEOUT.
- **Sửa:** truyền `{ timeout: 35_000 }` cho POST `/group-notices` và GET `/candidates`, giống `ZALO_MATCH_TIMEOUT_MS`. Có thể thêm một bước phòng thủ: khi send lỗi NETWORK_ERROR, ẩn "Sao chép" và "Đã gửi tay", refetch history và hiện "Kết quả chưa rõ, kiểm tra lịch sử trước khi gửi lại".
- **Độ tin cậy:** cao, vì đã đọc cả hai phía.

### H2. Đóng được dialog gửi khi request đang chạy; lỗi về sau bật hộp xác nhận "Gửi lại" lơ lửng

- **Vị trí:** `components/group-notice-send-dialog.tsx:73-79` (handleOpenChange không chặn khi `busy`), `:125` (HvModal nhận handler này), `:88-91` (onError gọi `setFailure` và `setConfirming`), `:246-258` (HvConfirmDialog là sibling, render ngoài HvModal).
- **Kịch bản:**
  1. Lần gửi chậm, owner sốt ruột bấm Esc, overlay hoặc X. Chỉ nút "Đóng" bị disable.
  2. Modal đóng, nhưng component vẫn mounted (nằm trong `GroupNoticeSendAction`) nên mutation callback vẫn chạy.
  3. Server trả OUTCOME_UNKNOWN thì `setConfirming` mở HvConfirmDialog "Gửi lại" đè lên trang, không có ngữ cảnh của modal.
  4. Owner bấm theo phản xạ thì client gửi `resend:true`, ra tin trùng.
  5. Nếu không, `failure` cũ vẫn còn khi mở lại: handleOpenChange chỉ reset lúc đóng, còn onError chạy sau lúc đó.
- **Sửa:**
  - `if (!next && busy) return;` trong handleOpenChange, hoặc ẩn X và chặn Esc khi pending (HvConfirmDialog đã làm đúng như vậy).
  - Trong onError và onSuccess, bỏ qua kết quả nếu dialog đã đóng (dùng ref `openRef`).
- **Độ tin cậy:** cao.

## Medium

### M1. "Gửi" và "Đã gửi tay" vẫn bật cho những lỗi mà server luôn từ chối

- **Vị trí:** `group-notice-send-dialog.tsx:141` và `:200`.
- **Vấn đề:**
  - RecordManual từ chối GROUP_NOT_BOUND, NOTHING_ISSUED, MONTH_NOT_CLOSED, PERIOD_MODEL_MISMATCH và 404, giống hệt send.
  - Dialog vẫn hiện nút "Sao chép" và "Đã gửi tay" khi `text !== ""` (text lấy từ preview vì các mã này không có rendered_text).
  - Nút "Gửi" bật cho đợt chưa phát hành hoặc tháng chưa chốt, dù `preview.data.period.issued` và `closed` đã có sẵn.
- **Kịch bản:** owner dán tay vào nhóm một thông báo cho kỳ chưa chốt (số liệu có thể còn đổi), bấm "Đã gửi tay" và nhận lỗi 409. Thông báo sai đã nằm trong nhóm.
- **Sửa:**
  - Chặn "Gửi" khi cycle chưa issued hoặc month chưa closed, và nói rõ lý do ngay trong dialog.
  - Ẩn copy và "Đã gửi tay" cho nhóm mã "điều kiện kỳ" và GROUP_NOT_BOUND.
- **Độ tin cậy:** cao về hành vi, trung bình về mức ảnh hưởng.

### M2. Preview trong dialog gửi lấy từ cache 30s nên có thể khác văn bản server thực sự gửi

- **Vị trí:** `hooks/use-group-notice-templates.ts:64-73` (staleTime mặc định 30s ở `providers.tsx`, thêm `keepPreviousData`).
- **Vấn đề:**
  - Các biến {lich_hoc}, {chuyen_khoan}, học phí đợt và số buổi (`groupnotice/catalog.go`) phụ thuộc lịch, thông tin chuyển khoản và dữ liệu kỳ.
  - Các mutation đó không invalidate `groupNoticeKeys.previews`.
- **Kịch bản:** owner sửa STK, quay lại và mở dialog trong vòng 30s. Dialog hiện STK cũ, owner duyệt rồi gửi, nhưng server render STK mới. Văn bản được duyệt khác văn bản được gửi.
- **Sửa:** riêng preview của dialog dùng `staleTime: 0` và `refetchOnMount: "always"`, đồng thời disable "Gửi" khi `preview.isFetching`.
- **Độ tin cậy:** trung bình-cao.

### M3. Chip @All chèn token thô; chèn sát chữ thì không thành mention, và không có tín hiệu nào cho owner

- **Vị trí:** `components/group-notice-template-editor.tsx:101-110` và `:163`.
- **Vấn đề:**
  - Server chỉ coi `@All` là mention khi ký tự kế tiếp không phải chữ, số hay `_` (`MentionAllIn`/`endsWord`). Chèn trước "Thông" sẽ thành "@AllThông", tức là text thường.
  - `preview.mentions` có trong schema nhưng không được hiển thị ở đâu cả.
- **Sửa:** chèn kèm khoảng trắng hoặc xuống dòng khi ký tự sau con trỏ là chữ hoặc số, và hiện "Sẽ nhắc @All: có/không" từ `preview.mentions`.
- **Độ tin cậy:** cao.

### M4. Picker bỏ qua `locked`: nhóm bị khoá mà owner chỉ là member vẫn gắn được, sau đó mọi lần gửi đều lỗi GROUP_LOCKED

- **Vị trí:** `components/group-picker-dialog.tsx:28-34` (blockedReason chỉ xét e2ee và bound_class) và `:181-186`.
- **Bằng chứng:** `CandidateGroup.locked` có trong swagger, và `zalo/service.go` preflight trả GROUP_LOCKED khi `locked && role == member`.
- **Kịch bản:** owner gắn nhóm, thấy cảnh báo về @All (vì may_mention_all=false), nghĩ là chấp nhận được. Lần gửi đầu tiên thất bại.
- **Sửa:** chặn hoặc cảnh báo khi `locked && role === "member"`, với copy riêng.
- **Độ tin cậy:** cao.

### M5. Link "xem lượt gửi tin nhắn" của ZALO_BUSY_DM_RUN trỏ sai kỳ

- **Vị trí:** `lib/group-notice-copy.ts:43` và `group-notice-send-dialog.tsx:295`.
- **Vấn đề:** link trỏ tới `/notifications/${periodId}` của kỳ đang gửi. Lượt DM đang giữ slot có thể thuộc kỳ hoặc lớp khác, và details không mang run period, nên trang đích không có banner nào.
- **Sửa:** đổi copy thành "đang có lượt gửi tin nhắn riêng, thử lại sau", hoặc link về trang tổng thông báo.
- **Độ tin cậy:** trung bình.

## Low

1. **Đếm ký tự không chuẩn hoá NFC.**
   - Vị trí: `group-notice-template-editor.tsx:84`, `units = draft.length`.
   - Server chạy `Normalize` (NFC, CRLF thành LF) trước `UTF16Len`. Gõ tiếng Việt bằng "Unicode tổ hợp" sẽ đếm dư, nên nút lưu bị chặn ở gần mốc 2000 dù server chấp nhận.
   - Sửa: `draft.normalize("NFC").replace(/\r\n?/g, "\n").length`.
2. **`listActiveClassesOfModel` đọc tuần tự tới 20 trang × 100 lớp.**
   - Vị trí: `api/group-notice-api.ts:121-139`.
   - Chạy mỗi lần mount hoặc đổi tab khi đã stale, cắt im lặng khi vượt 2000 lớp, và lặp lại logic list lớp của roster.
   - Sửa: filter `tuition_model` phía server, hoặc chỉ tải khi mở selector.
3. Sau khi xác nhận gửi lại mà gặp busy hoặc slow, nút "Thử lại" gửi `resend:false` nên hỏi xác nhận lần nữa. An toàn, chỉ phiền.
4. **Tiêu đề FailureNotice cố định "Chưa gửi được"** (`group-notice-send-dialog.tsx:281`), mâu thuẫn với ALREADY_SENT ("đã gửi lúc…"). Nên đặt tiêu đề theo kind.
5. TEMPLATE_INVALID khi gửi rơi vào copy mặc định "Không gửi được thông báo"; nên chỉ owner sang sửa mẫu.
6. **History khoá theo periodId** (`hooks/use-group-notice-send.ts:26,37`), trong khi notice_key của mô hình tháng dùng chung giữa các kỳ của nhiều GV trong cùng tháng. History của kỳ kia không được invalidate.
7. Sau lỗi bind GROUP_BOUND hoặc GROUP_NOT_FOUND (`group-picker-dialog.tsx:72`), danh sách ứng viên không được refetch nên dòng sai vẫn chọn được.
8. Copy `MENTION_ALL_UNAVAILABLE` khẳng định "sẽ bị từ chối" vô điều kiện, nhưng server chỉ từ chối khi mẫu có @All.
9. **Test lệch contract:** `__tests__/send-dialog.test.tsx:45` dùng `refusal()` luôn gắn `rendered_text`, kể cả với các mã server không trả details (GROUP_NOT_BOUND, ZALO_SLOW_TRY_AGAIN, NOTHING_ISSUED, MONTH_NOT_CLOSED, ZALO_NOT_LINKED trước render). Vì vậy test không phủ nhánh fallback về preview, cũng là nhánh của H1 và M1.
10. Ở editor cấp trung tâm, khi đổi lớp xem thử, `keepPreviousData` hiện nhãn kỳ của lớp cũ (mờ) trong lúc tải.
11. Nút gửi vẫn hiện khi state là `account_changed` hoặc `not_linked`. Khi gửi, server trả mã repick hoặc relink với copy đúng, nên chấp nhận được.

## Edge case tìm được khi scout

- Timeout giữa client và server (H1), đã xác nhận qua comment trong `send.go` và `zalo/service.go`.
- Mutation còn sống sau khi đóng modal (H2).
- `endsWord` của @All so với vị trí chèn (M3).
- Trường `locked` có trong contract nhưng UI không dùng (M4).
- notice_key dùng chung theo tháng so với key history theo kỳ (L6).
- RecordManual có cùng các guard điều kiện với send (M1).

## Đã kiểm chứng OK

- **Contract:** zod schema khớp Go DTO và swagger (GroupResponse, CandidateGroup, PreviewResponse, NoticeRecord, SendErrorDetails, Problem, MonthlyDueDayResponse). Request body `{group_id}`, `{body}`, `{body, period_id?}`, `{day}` (null thì xoá), `{period_id, resend}` và `{period_id}` đều đúng.
- **Gating:**
  - Staff chỉ thấy tên nhóm và thời điểm chọn. Không có group_id trong DOM, không có nút, và không gọi endpoint owner-only.
  - Section ở trang trung tâm là owner-only nhờ early return của `center-page.tsx`.
  - Template card và send action chỉ render khi `isOwner`.
- **Xác nhận gửi lại:** ALREADY_SENT và OUTCOME_UNKNOWN hiện `previous_at` và gửi `resend:true`. SEND_IN_PROGRESS không cho thử lại mà chỉ tải lại lịch sử. ZALO_BUSY_GROUP và ZALO_SLOW_TRY_AGAIN dùng `retry`, đúng như plan.
- **Double-click:** được chặn bởi `isPending` cùng guard phía server (slot và trạng thái sending).
- **Invalidation:** sau bind, unbind, lưu hoặc reset mẫu trung tâm và lớp, và đặt ngày hạn đều đúng.
- **Hooks:** debounce dọn timer đúng cách; không vi phạm rules of hooks; import của tuition đã chuyển hết sang `@/lib/hooks/use-debounced-value`.
- **Collections:** chỉ render 1 lớp mỗi lần, không có N+1.
- **Giới hạn ký tự:** lấy từ `max_units` của API; emoji được tính 2 unit (có test).

## Hành động đề xuất (theo thứ tự)

1. H1: timeout 35s cho send và candidates; không mời dán tay khi kết quả là NETWORK_ERROR.
2. H2: chặn đóng modal khi đang gửi; bỏ qua callback khi dialog đã đóng.
3. M1: chặn "Gửi" và "Đã gửi tay" theo `period.issued`/`closed` và theo nhóm mã lỗi.
4. M2: dialog preview dùng `staleTime: 0`.
5. M4 và M3: cảnh báo nhóm bị khoá; chip @All tự đệm khoảng trắng và hiển thị mentions.
6. M5, sau đó các mục Low.
7. Thêm test cho: lỗi NETWORK_ERROR khi gửi, đóng modal khi đang pending, và các mã lỗi không có details.

## Số liệu

- Typecheck (`ak host gate -- npm run typecheck`): pass.
- Test (`npx vitest run src/features/group-notice`): 5 file, 50/50 pass.
- Lint trên các path đã đụng: 0 lỗi, 1 cảnh báo có sẵn từ trước (`tuition-config-card.tsx:143`, ngoài phạm vi).
- Chưa đo coverage.

## Câu hỏi còn mở

- Brief yêu cầu "SEND_IN_PROGRESS và ZALO_BUSY_GROUP xử lý như nhau", nhưng plan phase 05 tách riêng hai mã: in_progress chỉ cho xem kết quả, retry thì cho thử lại. Code đang theo plan. Cần xác nhận lại ý định.
- Với NETWORK_ERROR khi gửi, có muốn chuyển hẳn sang trạng thái "chưa rõ" (giống OUTCOME_UNKNOWN) thay vì "thử lại" không?
