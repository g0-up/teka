---
phase: 3
title: "Web share card and public page"
status: completed
priority: P1
effort: "2d"
dependencies: [1, 2]
---

# Phase 3: Web share card and public page

## Goal

The owner manages the link from the class detail page, and a parent opens `/lich/<token>` on a
phone and reads the schedule without signing in.

## Context

Paths are relative to `apps/web/src/` unless stated. Follow `docs/frontend-guidelines.md`.

- Public-token feature to copy: `features/invitation/` (`routes.tsx`, `api/invitation-api.ts`
  `previewInvite`, `pages/accept-invite-page.tsx`, `__tests__/invitation-handlers.ts`).
- `layouts/auth-layout.tsx` redirects a signed-in user to `/`. The schedule page must not sit
  under it: an owner checking their own link while signed in would be bounced to the dashboard.
- Class detail info tab: `features/roster/components/class-info-tab.tsx` already receives
  `isOwner` and renders owner-only sections (line 88).
- Copy-to-clipboard and read-only link input: `features/invitation/components/copy-link-dialog.tsx`,
  `copyToClipboard` in `lib/utils`.
- Weekday and schedule labels: `features/roster/lib/roster-format.ts` (`formatWeekday`,
  `formatScheduleLabel`). Dates: `lib/utils/dates.ts`.
- nginx already sends `X-Robots-Tag: noindex, nofollow` and
  `Referrer-Policy: strict-origin-when-cross-origin` on every location
  (`apps/web/nginx-security-headers.conf`), so the token in the page path is not sent to other
  origins and no nginx change is needed.

## Requirements

Owner card ("Chia sẻ lịch học"), shown only when `isOwner`:

- No link: one line of explanation and a **Tạo link** button.
- Link exists: read-only input with the URL, **Sao chép**, **Đổi link** (confirm dialog: the old
  link stops working at once), **Tắt chia sẻ** (confirm dialog).
- Shows "Hết hạn ngày dd/mm/yyyy" from `expires_on`, or "Không hết hạn vì lớp chưa có ngày kết
  thúc" when it is null.
- Shows the standing warning: anyone holding the link can see the class's time and room.
- A 409 from create (archived or ended class) shows the API's message.

Public page `/lich/:token`:

- Mobile first, single column, no app navigation, no sign-in prompt.
- Header: center name, class name, room when set.
- "Lịch hằng tuần": one line per timetable row.
- Sessions grouped by week, each with weekday, date, start time and a status label: none for
  planned, "Đã học" for held, "Nghỉ" for cancelled, plus a "Học bù" tag when `makeup` is true.
- `start_time` and `date` are class wall-clock values, not instants: render them as received,
  never converted to the browser's zone.
- Empty window: "Chưa có buổi học nào trong thời gian tới."
- Any error from the API: one neutral state, "Link không còn hiệu lực. Vui lòng liên hệ trung
  tâm." No retry loop, no redirect to sign-in.
- Refetch on window focus with a 60-second stale time, so a cancelled session appears after the
  parent returns to the tab.
- Document title "Lịch học"; the token never appears in the title or in any analytics call.

## Files to Create / Modify

- Create: `features/schedule-link/index.ts`, `routes.tsx`
- Create: `features/schedule-link/schemas/schedule-link-schemas.ts` (zod; the public schema is
  strict so an unexpected field fails the web test as well)
- Create: `features/schedule-link/api/schedule-link-api.ts` (`getClassScheduleLink`,
  `issueClassScheduleLink`, `revokeClassScheduleLink`, `viewPublicSchedule`)
- Create: `features/schedule-link/hooks/use-class-schedule-link.ts`, `use-public-schedule.ts`
- Create: `features/schedule-link/components/class-schedule-link-card.tsx`,
  `public-schedule-view.tsx`
- Create: `features/schedule-link/pages/public-schedule-page.tsx`
- Create: `features/schedule-link/__tests__/schedule-link-handlers.ts`,
  `class-schedule-link-card.test.tsx`, `public-schedule-page.test.tsx`,
  `schedule-link-schemas.test.ts`
- Modify: `app/router.tsx` — mount `scheduleLinkRoutes` as a direct child of `RootLayout`,
  outside both `AuthLayout` and `ProtectedRoute`
- Modify: `features/roster/components/class-info-tab.tsx` — render the card when `isOwner`
- Modify: `test/msw/handlers.ts` if feature handlers are registered centrally there

## Tasks & Steps

1. Schemas and API functions. `viewPublicSchedule` posts the token in the body, as
   `previewInvite` does. Confirm in `lib/api/client.ts` that a 404 on this call does not trigger
   the refresh or sign-in redirect path; if it would, use the same escape `previewInvite` uses.
2. Hooks with query keys scoped by class id (owner) and by token (public). Issue and revoke
   update the owner query from the mutation result.
3. Owner card and its confirm dialogs; wire it into `class-info-tab.tsx`.
4. Public page, its view component and the route. Check the page at 360 px width.
5. MSW handlers and tests:
   - card: no link, create, copy, rotate replaces the URL, revoke returns to the empty state,
     hidden for a non-owner, 409 message shown;
   - page: renders timetable and sessions with "Nghỉ", "Học bù" and "Đã học"; neutral state on
     404; renders while a signed-in session exists (no redirect); empty state;
   - schema: rejects a payload carrying an extra field.

## Verification

- `cd apps/web && ak host gate -- npx vitest run src/features/schedule-link src/features/roster`
- `make lint-web`
- `cd apps/web && ak host gate -- npm run build`
- Manual at 360 px: open the link in a private window; open it again in a window signed in as
  the owner; rotate and confirm the first window shows the neutral state after refocus.

## Risk Assessment

| Risk | Signal | Response |
|---|---|---|
| The shared API client treats the public 404 as an auth failure | The page test sees a redirect to `/login` | Reuse the mechanism `previewInvite` relies on; do not add a second HTTP client |
| The card crowds the info tab | Visual check | Place it directly under "Lịch học hàng tuần", collapsed to one line when no link exists |

## Security Considerations

- The page loads no authenticated data and reads nothing from the auth store.
- No third-party script, font or image is added to this route, so the URL is not disclosed in
  outbound requests.

## Todo

- [x] Schemas, API functions, hooks
- [x] Owner card wired into the class info tab
- [x] Public page and route outside the auth layouts
- [x] MSW handlers and tests pass
- [x] Lint, typecheck and build pass
- [x] Mobile check done by the e2e spec at 375px (no sideways scroll); no check on a real phone

## Success Criteria

The owner creates, copies, rotates and turns off the link from the class page; a private browser
window shows the schedule at `/lich/<token>`; a signed-in browser shows the same page.
