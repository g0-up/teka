// Public surface of the zalo feature: the teacher's personal Zalo link
// (status, link/unlink flow) and friend list, which the profile card, the
// roster contact mapping and the collections reminders all read. It has no
// pages of its own.
export { ZALO_MATCH_MAX_PHONES, ZALO_MATCH_REQUEST_SIZE } from "./api/zalo-api";
export {
  useMatchZaloFriends,
  useSendZaloFriendRequest,
  useStartZaloLink,
  useUnlinkZalo,
  useZaloFriends,
  useZaloLinkStatus,
  useZaloStatus,
  ZALO_MAX_POLL_ERRORS,
  zaloKeys,
} from "./hooks/use-zalo";
export { isTerminalLinkState, ZALO_CONSENT } from "./schemas/zalo-schemas";
export type { ZaloFriend, ZaloFriendMatch } from "./schemas/zalo-schemas";
