# Nghiên cứu: giao thức nhóm Zalo (liệt kê nhóm, thông tin nhóm, gửi tin @All)

Ngày: 2026-12-20. Người viết: researcher. Không sửa code.

## Kết luận

Cả ba lời gọi đều port được ngay. Ba nguồn độc lập trùng nhau về endpoint, method, service key và dạng payload: zcago, zca-js và ghi chép dịch ngược bundle Zalo PC của zalor. zalor còn có bản bắt gói thật của `getlg/v4`, `getmg-v2` và `group/sendmsg`. Chưa có nguồn nào khẳng định ba điểm: mã lỗi khi bị từ chối @All, giới hạn độ dài tin phía server và mã lỗi "đã rời nhóm". Ba điểm này phải kiểm bằng spike với tài khoản thật.

- 2000 ký tự vừa: client PC tự cắt tin dài ở 3000 đơn vị UTF-16. Giới hạn cứng của server thì chưa xác minh.
- Theo bundle PC, trưởng nhóm và phó nhóm luôn được @All. Thành viên thường được @All khi nhóm có `visibility` 0 và tối đa 99 thành viên. Trong Cộng đồng (`type` 2), chỉ trưởng và phó nhóm được @All. Đây là chốt chặn ở UI client. Server phản ứng thế nào khi vi phạm thì CHƯA XÁC MINH.
- Ở code hiện tại có một lỗ hổng cần sửa cùng: `decryptDataField` (`protocol/client.go:360-361`) biến lỗi của envelope bên trong thành `fmt.Errorf` có kèm `ErrorMessage`, nên mất `*APIError`. Vì vậy AC4 (phân biệt phiên chết với đã rời nhóm) không làm được nếu Zalo trả lỗi ở lớp trong. zca-js kiểm cả hai lớp (`src/utils.ts:647-667`).

## Nguồn và độ tin cậy

| Nguồn | Phiên bản đã đọc | Độ tin cậy |
|---|---|---|
| zcago (Go, MIT, nguồn port của mình) | `d4ff65b`, 2026-09-08 | Cao: cùng ngôn ngữ, cùng helper |
| zca-js (TS, thư viện gốc, được dùng rộng) | `7d514b9`, 2026-11-27, v2.4.0 | Cao |
| goclaw, nhánh nhóm của protocol cá nhân | `9a3cc08`, 2026-12-20 | Trung bình: port của zca-js. Lưu ý `internal/channels/zalo/zalo.go` là kênh **OA Bot API**, không phải giao thức cá nhân. Nhánh nhóm cá nhân nằm ở `internal/channels/zalo/personal/protocol/{send,contacts}.go` |
| zalor `docs/re/*` (dịch ngược bundle Zalo PC và bắt gói web thật) | `c522979`, 2026-12-18, repo 0 sao | Cao về dạng wire: có capture thật, đối chiếu với bundle PC. Thấp về cộng đồng và độ bền lâu dài |
| Issue zca-js #16, #105, #229, #309, #328, #379 | đọc qua `gh api` | Trung bình: lời maintainer, không phải đặc tả |
| Bài viết fptshop, thegioididong | 2023-2024 | Thấp: chỉ dùng cho hành vi người dùng thấy |

Đường dẫn dưới đây tính từ gốc từng repo.

## 1. Liệt kê nhóm của tài khoản: `getlg/v4`

- **Endpoint:** `GET {group_poll}/api/group/getlg/v4`. Service key: `group_poll`.
  - zcago `api/get_all_groups.go:27-31`; zca-js `src/apis/getAllGroups.ts:11-16`; goclaw `personal/protocol/contacts.go:125-131`.
  - Bắt gói thật: zalor `docs/re/web-api-catalog.md:133,240`.
- **Request:** không có `params`. Query chỉ có `zpw_ver` và `zpw_type`: `makeURL(sess, base+"/api/group/getlg/v4", nil, true)`. Không cần gọi `encryptPayload`.
- **Response:** envelope ngoài `{error_code, data:"<AES>"}`. Giải mã bằng `decryptDataField`, được `{"version":"<numstr>","gridVerMap":{"<groupId>":"<numstr version>"}}` (zcago `get_all_groups.go:12-17`, zca-js `getAllGroups.ts:3-8`). Ta chỉ cần lấy các key của `gridVerMap` làm danh sách id.
- **Giới hạn:** chỉ trả id, không có tên nhóm (maintainer zca-js nói ở issue #16). Không thấy phân trang.
- **Lỗi:** chỉ có mã chung `-3` (phiên chết, `protocol/errors.go:9`). Chưa thấy mã riêng cho lời gọi này.
- **Chữ ký đề xuất:**
  ```go
  // FetchGroupIDs lists the ids of every group the account belongs to.
  func FetchGroupIDs(ctx context.Context, sess *Session) ([]string, error)
  ```
- **Test payload:** kiểm method GET, path `/api/group/getlg/v4`, query không có `params`, có `zpw_ver`. Response giả lập bằng `encryptedEnvelope(t, `{"version":"1","gridVerMap":{"g1":"5"}}`)`.

## 2. Thông tin nhóm theo lô: `getmg-v2`

- **Endpoint:** `POST {group}/api/group/getmg-v2`, form `params=<AES>`. Service key: `group`.
  - zcago `api/get_group_info.go:79-101`; zca-js `src/apis/getGroupInfo.ts:42-71`; goclaw `contacts.go:170-210`.
  - Bắt gói thật: zalor `web-api-catalog.md:134,241`.
- **Payload (trước khi mã hoá):** `gridVerMap` là một **chuỗi JSON**, không phải object lồng nhau. Mọi version đặt bằng 0:
  ```json
  {"gridVerMap":"{\"<groupId1>\":0,\"<groupId2>\":0}"}
  ```
  Nếu gửi version thật, server chỉ trả nhóm đó trong `unchangedsGroup` và không có thông tin (goclaw `contacts.go:176-178`; zalor `docs/re/cache-system.md:140-143`). Upstream không gửi `imei` cho lời gọi này.
- **Response `data` (sau giải mã):**
  ```json
  {"removedsGroup":[], "unchangedsGroup":[], "gridInfoMap":{"<id>":{GroupInfo}}}
  ```
  Các trường của `GroupInfo` mà mình cần (zcago `model/group.go:60-84`, zca-js `src/models/Group.ts:117-146`, capture zalor `web-api-catalog.md:243-251`):

  | Trường | Kiểu | Ý nghĩa |
  |---|---|---|
  | `groupId` | string | id nhóm |
  | `name` | string | tên nhóm |
  | `avt`, `fullAvt` | string | ảnh đại diện. Có thể rỗng khi nhóm chưa đặt ảnh (issue #175) |
  | `totalMember` | int | số thành viên |
  | `creatorId` | string | trưởng nhóm |
  | `adminIds` | []string | phó nhóm |
  | `type` | int | 1 = nhóm, 2 = Cộng đồng (`model/group.go:13-18`) |
  | `visibility` | int | dùng trong luật @All |
  | `e2ee` | int | 1 = nhóm mã hoá đầu cuối |
  | `setting.lockSendMsg` | int | 1 = chỉ trưởng và phó nhóm được nhắn |

- **Vai trò của mình:** Zalo chỉ có ba vai trò: trưởng nhóm, phó nhóm, thành viên. "Admin" chính là phó nhóm. Cách tính: `creatorId == sess.UID` là trưởng nhóm; `sess.UID` có trong `adminIds` là phó nhóm; còn lại là thành viên. Nguồn: maintainer zca-js ở issue #309, zalor `docs/re/group-admin.md:110-122`. Xét `creatorId` trước, vì chưa rõ `adminIds` có chứa trưởng nhóm hay không. `sess.UID` có từ lúc đăng nhập bằng cookie (`protocol/auth.go:105`).
- **Thành viên:** đừng dựa vào `memberIds`. Capture cho thấy mảng này rỗng; danh sách thành viên đi qua `memVerList` và `social/group/members` (zalor `web-api-catalog.md:253-254`). Việc mình còn trong nhóm hay không thì xét bằng hai cách: id còn trong `getlg/v4`, và id không nằm trong `removedsGroup`. Client PC cũng xoá nhóm khỏi cache khi nhóm nằm trong `removedsGroup` hoặc gặp lỗi `GROUP_NO_EXIST`/`NO_MEMBER_IN_GROUP` (zalor `cache-system.md:152-155`).
- **Cỡ lô:** zcago và zca-js không giới hạn. Client PC gửi mọi nhóm đổi version trong một lần gọi. goclaw cắt lô 50 với chú thích "Zalo rejects large payloads" (`contacts.go:99-100`). Nên dùng 50 cho đến khi spike chứng minh ngược lại. Giới hạn thật của server CHƯA XÁC MINH.
- **Chữ ký đề xuất:** để người gọi tự cắt lô, giống `FindUser`.
  ```go
  const MaxGroupInfoBatch = 50

  type GroupRole string // "owner" | "deputy" | "member"

  // GroupInfo is decoded down to what the class group picker shows.
  type GroupInfo struct {
      GroupID     string   `json:"groupId"`
      Name        string   `json:"name"`
      Avatar      string   `json:"avt,omitempty"`
      TotalMember int      `json:"totalMember"`
      Type        int      `json:"type"`
      CreatorID   string   `json:"creatorId"`
      AdminIDs    []string `json:"adminIds"`
      Visibility  int      `json:"visibility"`
      E2EE        int      `json:"e2ee"`
      Setting     struct{ LockSendMsg int `json:"lockSendMsg"` } `json:"setting"`
  }
  func (g GroupInfo) RoleOf(uid string) GroupRole

  // FetchGroupInfo returns info for up to MaxGroupInfoBatch groups, plus the
  // ids Zalo reports as removed (left, kicked or disbanded).
  func FetchGroupInfo(ctx context.Context, sess *Session, groupIDs []string) (map[string]GroupInfo, []string, error)
  ```
- **Test payload:** giải mã `params` rồi kiểm `gridVerMap` là string, và khi parse ra thì là `{"g1":0,"g2":0}`. Kiểm lỗi khi danh sách rỗng hoặc dài quá 50. Kiểm `RoleOf` cho cả ba vai trò.

## 3. Gửi tin văn bản vào nhóm với @All

- **Endpoint:** `POST {group}/api/group/{sendmsg|mention}?nretry=0&zpw_ver&zpw_type`, form `params=<AES>`. Service key: `group`.
  - Tin có mention đi `/api/group/mention`; tin không có mention đi `/api/group/sendmsg`.
  - zcago `api/send_message.go:238-248,343-351`; zca-js `src/apis/sendMessage.ts:192,386-389`; zalor `docs/re/rich-text.md:111` (PC cmd 11198).
  - Không phải `/api/message/sms`. goclaw chỉ có `sendmsg` (`personal/protocol/send.go:21-23`).
- **Payload (trước khi mã hoá):** zcago `send_message.go:326-337`; zca-js `sendMessage.ts:364-373`.
  ```json
  {"message":"...Trung tâm cảm ơn @All ba mẹ...","clientId":1766200000000,"ttl":0,
   "visibility":0,"grid":"<groupId>","imei":"<sess.IMEI>",
   "mentionInfo":"[{\"pos\":123,\"len\":4,\"uid\":\"-1\",\"type\":1}]"}
  ```
  - Dùng `grid`, không dùng `toid`.
  - `mentionInfo` là **chuỗi JSON**. Chỉ có khi có mention; khi có thì đổi path sang `/mention`.
  - `type` là 1 khi `uid == "-1"` (@All) và 0 khi nhắc một người (zcago `model/message.go:205-220`; zca-js `sendMessage.ts:274-281`; zalor `rich-text.md:119-120`). Thứ tự key của PC là `pos,len,uid,type`; zcago dùng thứ tự `uid,pos,len,type`. Server không có vẻ để ý thứ tự.
  - **`imei`:** zcago và zca-js bỏ `imei` với nhóm và vẫn chạy. Bản bắt gói thật của web client có `imei` trong `sendmsg` (zalor `web-api-catalog.md:319`, `crates/zalo-client/src/api/group.rs:248-258`). Nên giữ `imei` để giống client thật. Payload `mention` của PC là `{grid,message,clientId,mentionInfo,language,visibility}+buildParams` (`rich-text.md:116`); có `imei` hay không thì CHƯA XÁC MINH.
  - `visibility` 0 là giá trị mọi nguồn dùng. PC lấy qua `getVisibility(conv)`, "0 cho nhóm thường" (zalor `api-verification.md:65`). Giá trị cho Cộng đồng CHƯA XÁC MINH.
- **Offset:** `pos` và `len` tính bằng **đơn vị UTF-16** trên đúng chuỗi `message` gửi đi (zalor `rich-text.md:18-25`). zcago kiểm tổng `len` bằng `len(utf16.Encode([]rune(msg)))` (`send_message.go:130`). Template mẫu có emoji ngoài BMP: 📌 chiếm 2 đơn vị, ❣️ (U+2763 U+FE0F) chiếm 2, ✅ chiếm 1. Nếu đếm bằng byte hay rune thì mention lệch. Text mention phải đúng `@All` với `len` 4.
- **Response:** `data` giải mã ra `{"msgId":<number|numstr>}`, giống DM (zcago `send_message.go:96-101`; capture `web-api-catalog.md:319`). Dùng lại `json.Number` như `send.go`.
- **@All có báo cho mọi người không:** có. Client chính thức vẫn đẩy thông báo cho tin @All kể cả khi nhóm bị tắt tiếng (`isGroupMentionAllMuted`, zalor `docs/settings.md:63`). Nhưng từng thành viên có thể tắt riêng "Báo tin nhắc tên @" ([thegioididong](https://www.thegioididong.com/tin-tuc/cach-tat-thong-bao-tag-all-tren-zalo-1555242)). Vì vậy không đảm bảo 100% thành viên nhận thông báo.
- **Ai được @All:** theo bundle PC (zalor `rich-text.md:125-130`):
  - Trưởng nhóm và phó nhóm luôn được.
  - Thành viên được khi `visibility == 0` và nhóm có tối đa `maxMemberMentionAll` thành viên (mặc định 99). Hoặc khi bật cờ cộng đồng, thành viên được nếu nhóm không phải Cộng đồng.
  - Với Cộng đồng, chỉ trưởng và phó nhóm được @All. Khớp với [fptshop](https://fptshop.com.vn/tin-tuc/thu-thuat/cach-su-dung-tro-chuyen-cong-dong-tren-zalo-183298).
  - Đây là chốt chặn ở UI. Khi thành viên thường vẫn gửi `uid:-1`, server trả mã lỗi gì, hạ thành tin thường hay vẫn cho qua: CHƯA XÁC MINH, không nguồn nào ghi.
  - Riêng `setting.lockSendMsg == 1` thì thành viên thường không gửi được tin nào (`group-admin.md:122`). Mã lỗi CHƯA XÁC MINH.
- **Độ dài tối đa:** không có nguồn chính thức.
  - Client PC tự cắt tin ở 3000 ký tự (đơn vị UTF-16) và tính lại mention cho từng đoạn (zalor `rich-text.md:132`). Server vì thế nhận được ít nhất các đoạn 3000.
  - Hằng số 2000 của goclaw (`personal/send.go:14`) chỉ là kích cỡ goclaw tự cắt. Nó lấy theo giới hạn 2000 của OA Bot API (`zalo.go:1-6,30`), không phải giới hạn của giao thức cá nhân.
  - Maintainer zca-js trả lời ở issue #229 là "không rõ, có thể 1000 từ".
  - Kết luận: 2000 vừa, kèm điều kiện spike xác nhận. Nên tự kiểm `len(utf16.Encode([]rune(text))) <= 2000` trước khi gửi.
- **Mã lỗi đã biết:**

  | Mã | Ý nghĩa | Nguồn |
  |---|---|---|
  | `-3` | phiên chết | `protocol/errors.go:9` |
  | `114` | tham số không hợp lệ | zcago `errs/zalo_api_error.go:8`, issue #379 |
  | `123` | "Không thể nhận tin nhắn từ bạn" | Ở DM: người nhận chặn người lạ (#229). Ở nhóm: issue #328 vẫn mở, maintainer *đoán* do nhóm E2EE |
  | `166` | "chỉ trưởng hoặc phó nhóm" | Gặp ở thao tác duyệt thành viên (`group-admin.md:105`). Chưa thấy gắn với gửi tin |
  | `GROUP_NO_EXIST`, `NO_MEMBER_IN_GROUP` | nhóm không còn hoặc mình không còn trong nhóm | Tên có trong bundle PC, **giá trị số CHƯA XÁC MINH** |

- **Nhóm E2EE:** nhóm có `e2ee == 1` gửi qua `/api/e2ee/pc/group/{sms,mention}` với mã hoá sender-key, không phải `sendmsg` (zalor `docs/re/e2ee.md:352-353,379-383`). Mặc định E2EE nhóm đang tắt. Nên không cho gắn hoặc gửi vào nhóm có `e2ee == 1`, và báo lỗi rõ.
- **Chữ ký đề xuất:**
  ```go
  // Mention is one mentionInfo entry; Pos and Len are UTF-16 code units of the text.
  type Mention struct{ Pos, Len int; UID string }

  // MentionAllIn returns an @All mention for every "@All" in text, offsets in UTF-16 units.
  func MentionAllIn(text string) []Mention

  // SendGroupMessage sends text to a group, via /mention when mentions is
  // non-empty and /sendmsg otherwise, and returns Zalo's msgId.
  func SendGroupMessage(ctx context.Context, sess *Session, groupID, text string, mentions []Mention) (string, error)
  ```
- **Test payload** (theo mẫu `send_test.go`, đặt `ZpwServiceMapV3.Group`):
  - Không có mention thì path là `/api/group/sendmsg`, không có key `mentionInfo` và `toid`, có `grid`, `visibility` 0, `ttl` 0, `clientId`.
  - Có @All thì path là `/api/group/mention`. `mentionInfo` là string, parse ra `[{"pos":P,"len":4,"uid":"-1","type":1}]`, với P đúng cho một text có 📌 và ❣️ đứng trước.
  - Query có `nretry=0`. `msgId` dạng số và dạng chuỗi đều parse được. Text rỗng thì báo lỗi. Tổng `len` vượt độ dài text thì báo lỗi (giống zcago `ErrInvalidMention`).

## Việc cần sửa cùng ở code hiện tại

`decryptDataField` (`protocol/client.go:360-361`) nên trả `&APIError{Op, Code: inner.ErrorCode}` thay vì `fmt.Errorf` có kèm `ErrorMessage`. Có hai lý do:

1. Tầng service (`zalo/service.go:289`) chỉ nhận ra `-3` qua `errors.As(*APIError)`. Lỗi nhóm trả ở lớp trong sẽ không phân loại được.
2. Code hiện tại để lọt `ErrorMessage` vào chuỗi lỗi, trái với tài liệu của `APIError` (`errors.go:14-16`).

Đây là thay đổi hợp đồng dùng chung. Cần chạy lại các test của `protocol` và `zalo`.

## Rủi ro và đánh giá

- **Rủi ro áp dụng:** cao, nhưng là rủi ro đã biết. Giao thức không chính thức. zca-js đã nhiều lần phải sửa theo Zalo, ví dụ commit mới nhất "adjust to latest Zalo Web behavior". Gửi hàng loạt có thể bị khoá tài khoản và đòi eKYC (issue #405). Mỗi lớp mỗi kỳ chỉ gửi một tin, nên khối lượng thấp.
- **Mức khớp kiến trúc:** tốt. Cả ba lời gọi dùng đúng các helper đang có (`encryptPayload`, `makeURL`, `ServiceURL(sess,"group"|"group_poll")`, `decryptDataField`, `Response[*string]`). Không cần dependency mới; `unicode/utf16` thuộc stdlib.
- **Nghiên cứu này không làm:** không gọi thử với tài khoản thật. Không đọc trực tiếp bundle Zalo PC; chỉ dựa vào ghi chép của zalor, repo một người viết và chưa có cộng đồng kiểm chứng. Không kiểm tra Zalo Cộng đồng.

## Điểm chưa xác minh, cần spike với tài khoản thật

1. Thành viên thường gửi `uid:-1` vào nhóm trên 99 người, hoặc vào Cộng đồng: server trả mã lỗi gì, hay hạ thành tin thường?
2. Giới hạn độ dài thật của server cho `sendmsg` và `mention`: thử 2000, 3000 và 5000 đơn vị UTF-16 có emoji. Mã lỗi khi vượt?
3. Giá trị số của `GROUP_NO_EXIST` và `NO_MEMBER_IN_GROUP` khi gửi vào nhóm đã rời hoặc đã giải tán. Lỗi nằm ở envelope ngoài hay trong?
4. Mã lỗi khi `lockSendMsg == 1` và mình là thành viên thường.
5. `getmg-v2` với 50 id hoặc hơn có bị từ chối không? Cỡ lô tối đa thật?
6. `adminIds` có chứa `creatorId` không? `creatorId` của nhóm do chính mình tạo có bằng `sess.UID` không?
7. `/api/group/mention` có cần hoặc chấp nhận `imei` và `language` không? `visibility` của Cộng đồng là gì?
8. Lỗi `123` khi gửi nhóm (issue #328) có thật do `e2ee` không? Nhóm có `e2ee == 1` trả lời ra sao với `sendmsg`?
9. Văn bản do trình duyệt gửi lên có thể ở dạng NFD (dấu tiếng Việt tách rời). Phải tính offset trên đúng chuỗi gửi đi và xác nhận Zalo hiển thị @All đúng chỗ.

Status: DONE_WITH_CONCERNS
Summary: Endpoint, payload, response của getlg/v4, getmg-v2 và group/sendmsg|mention đã xác nhận chéo từ zcago, zca-js và capture/bundle PC qua zalor; đề xuất chữ ký Go và test payload. Quyền @All, độ dài tối đa phía server và mã lỗi "đã rời nhóm" chưa xác minh.
Concerns/Blockers: decryptDataField làm mất mã lỗi lớp trong (cần sửa để đạt AC4); các điểm 1-9 ở trên cần spike tài khoản thật.
