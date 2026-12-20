// Package protocol speaks Zalo's personal-account web protocol.
//
// It is a reverse-engineered, unofficial client. Zalo publishes no contract for
// any endpoint used here, ships no compatibility guarantee, and can change the
// wire format without notice — when that happens this package breaks and has to
// be re-ported. Keep it small for exactly that reason.
//
// Scope: authentication — QR link (LoginQR) and cookie re-login
// (LoginWithCredentials), plus the Session and Credentials values that carry
// state between them; the friend list (FetchFriends); text DMs (SendMessage);
// phone-to-account lookup (FindUser); single friend requests
// (SendFriendRequest); and the account's own groups — their ids
// (FetchGroupIDs), batched info and the account's role in each
// (FetchGroupInfo), and a text message with an optional @All mention
// (SendGroupMessage). Group calls need the group service URLs, which only a
// cookie login fetches. Group management, reading group messages, E2EE groups,
// media, and the WebSocket listener are deliberately absent.
//
// Every refusal Zalo reports, in the outer envelope or in the encrypted inner
// one, surfaces as *APIError carrying only the operation and the code. A group
// send that fails before its request could reach Zalo wraps ErrNotSent; any
// other send failure leaves the outcome unknown.
//
// The package is quarantined: it imports nothing from the rest of Teka, so it
// can be deleted or swapped wholesale. Credentials produced here are full
// account-takeover material — callers must encrypt them at rest and keep them
// out of logs and API responses.
//
// Ported from zcago (MIT): https://github.com/amrakk/zcago
package protocol
