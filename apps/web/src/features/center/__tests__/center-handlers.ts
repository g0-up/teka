import { http, HttpResponse } from "msw";

import {
  ALL_PERMISSION_KEYS,
  API_URL,
  DEFAULT_CENTER_PERMISSIONS,
  fail,
  ok,
} from "@/test/msw/handlers";
import { server } from "@/test/msw/server";

import type {
  CatalogItem,
  CatalogKind,
  CreateCatalogItemInput,
  UpdateCatalogItemInput,
} from "../schemas/billing-catalog-schemas";
import type {
  CenterMe,
  CenterMeMember,
  CenterMeOwner,
  CenterMember,
  TransferInfo,
  TransferInfoInput,
} from "../schemas/center-schemas";
import type { CenterPermissions, MemberPermissions } from "../schemas/permission-schemas";

let memberCounter = 0;

export function makeMember(overrides: Partial<CenterMember> = {}): CenterMember {
  memberCounter += 1;
  return {
    id: `20000000-0000-4000-8000-${String(memberCounter).padStart(12, "0")}`,
    full_name: `Giáo Viên ${memberCounter}`,
    phone: `+8490200${String(memberCounter).padStart(4, "0")}`,
    is_owner: false,
    ...overrides,
  };
}

/** `centers.MeResponse` — the owner's read model. */
export function makeCenterMeOwner(
  overrides: Partial<Omit<CenterMeOwner, "center">> & {
    center?: Partial<CenterMeOwner["center"]>;
  } = {},
): CenterMeOwner {
  return {
    center: {
      id: "30000000-0000-4000-8000-000000000001",
      name: "Trung Tâm Bình Minh",
      is_owner: true,
      transfer_info: null,
      transfer_info_updated_at: null,
      ...overrides.center,
    },
    members: overrides.members ?? [makeMember({ is_owner: true })],
    // The server folds the owner bypass into the effective array.
    permissions: overrides.permissions ?? ALL_PERMISSION_KEYS,
  };
}

/** `centers.MemberMeResponse` — a non-owner member's read model. */
export function makeCenterMeMember(overrides: Partial<CenterMeMember> = {}): CenterMeMember {
  return {
    center_name: "Trung Tâm Bình Minh",
    permissions: [],
    ...overrides,
  };
}

/**
 * Scripts `GET /centers/me`: each call answers the next payload, repeating
 * the last one — so a test can hand the pre-action roster then the
 * post-refetch one. Returns a live call counter for refetch assertions.
 */
export function mockCenterMe(...payloads: CenterMe[]): { calls: number } {
  const record = { calls: 0 };
  server.use(
    http.get(`${API_URL}/centers/me`, () => {
      const current = Math.min(record.calls, payloads.length - 1);
      record.calls += 1;
      return HttpResponse.json(ok(payloads[current]));
    }),
  );
  return record;
}

/** One member's RBAC row for the permissions read model (no role, no overrides). */
export function makeMemberPermissions(
  member: CenterMember,
  overrides: Partial<MemberPermissions> = {},
): MemberPermissions {
  return {
    teacher_id: member.id,
    full_name: member.full_name,
    role_id: null,
    role_key: "",
    grants: [],
    denies: [],
    assignment_version: 1,
    ...overrides,
  };
}

/** The default read model (3 empty roles) with the given member rows. */
export function makeCenterPermissions(
  overrides: Partial<CenterPermissions> = {},
): CenterPermissions {
  return { ...DEFAULT_CENTER_PERMISSIONS, ...overrides };
}

/**
 * Scripts `GET /centers/me/permissions` like `mockCenterMe`: each call
 * answers the next payload, repeating the last one, so a test can hand the
 * pre-mutation model and then the post-refetch one.
 */
export function mockCenterPermissions(...payloads: CenterPermissions[]): { calls: number } {
  const record = { calls: 0 };
  server.use(
    http.get(`${API_URL}/centers/me/permissions`, () => {
      const current = Math.min(record.calls, payloads.length - 1);
      record.calls += 1;
      return HttpResponse.json(ok(payloads[current]));
    }),
  );
  return record;
}

let catalogCounter = 0;

/** `billing.CatalogItemResponse`: an other charge by default. */
export function makeCatalogItem(overrides: Partial<CatalogItem> = {}): CatalogItem {
  catalogCounter += 1;
  const kind = overrides.kind ?? "other_charge";
  return {
    id: `40000000-0000-4000-8000-${String(catalogCounter).padStart(12, "0")}`,
    kind,
    name: `Khoản ${catalogCounter}`,
    default_amount: kind === "other_charge" ? 100000 : null,
    created_at: "2026-12-01T03:00:00Z",
    updated_at: "2026-12-01T03:00:00Z",
    ...overrides,
  };
}

const foldName = (name: string) => name.trim().split(/\s+/).join(" ");

function nameTaken(items: CatalogItem[], kind: CatalogKind, name: string, exceptId?: string) {
  const wanted = foldName(name).toLowerCase();
  return items.some(
    (item) => item.kind === kind && item.id !== exceptId && item.name.toLowerCase() === wanted,
  );
}

function sortCatalog(items: CatalogItem[]): CatalogItem[] {
  return [...items].sort((a, b) => a.kind.localeCompare(b.kind) || a.name.localeCompare(b.name));
}

const nameTakenResponse = () =>
  HttpResponse.json(
    fail("CATALOG_NAME_TAKEN", "another item of this list already uses this name"),
    { status: 409 },
  );

const catalogNotFound = () =>
  HttpResponse.json(fail("NOT_FOUND", "billing catalog item not found"), { status: 404 });

/**
 * An in-memory `/billing-catalog` that behaves like the API: the list comes
 * back ordered by kind then name, names are folded and unique per kind case
 * aside (409 `CATALOG_NAME_TAKEN`), the kind never changes on update, and a
 * deleted item disappears from the list. Returns the live store plus the
 * request bodies the test can assert on.
 */
export function mockBillingCatalog(initial: CatalogItem[] = []) {
  const record = {
    items: [...initial],
    listCalls: 0,
    created: [] as CreateCatalogItemInput[],
    updated: [] as { id: string; body: UpdateCatalogItemInput }[],
    deleted: [] as string[],
  };
  server.use(
    http.get(`${API_URL}/billing-catalog`, () => {
      record.listCalls += 1;
      return HttpResponse.json(ok(sortCatalog(record.items)));
    }),
    http.post(`${API_URL}/billing-catalog`, async ({ request }) => {
      const body = (await request.json()) as CreateCatalogItemInput;
      record.created.push(body);
      if (nameTaken(record.items, body.kind, body.name)) return nameTakenResponse();
      const item = makeCatalogItem({
        kind: body.kind,
        name: foldName(body.name),
        default_amount: body.default_amount,
      });
      record.items.push(item);
      return HttpResponse.json(ok(item), { status: 201 });
    }),
    http.put(`${API_URL}/billing-catalog/:id`, async ({ params, request }) => {
      const id = String(params.id);
      const body = (await request.json()) as UpdateCatalogItemInput;
      record.updated.push({ id, body });
      const index = record.items.findIndex((item) => item.id === id);
      const current = record.items[index];
      if (!current) return catalogNotFound();
      if (nameTaken(record.items, current.kind, body.name, id)) return nameTakenResponse();
      const next = { ...current, name: foldName(body.name), default_amount: body.default_amount };
      record.items[index] = next;
      return HttpResponse.json(ok(next));
    }),
    http.delete(`${API_URL}/billing-catalog/:id`, ({ params }) => {
      const id = String(params.id);
      record.deleted.push(id);
      if (!record.items.some((item) => item.id === id)) return catalogNotFound();
      record.items = record.items.filter((item) => item.id !== id);
      return HttpResponse.json(ok({ deleted: true }));
    }),
  );
  return record;
}

/**
 * `PUT /centers/me/transfer-info`: echoes the trimmed value back the way the
 * server does (blank clears to null) unless `failure` scripts an error, and
 * records every body it receives.
 */
export function mockSetTransferInfo(failure?: {
  status: number;
  code: string;
  message: string;
  fields?: Record<string, string>;
}): { bodies: TransferInfoInput[] } {
  const record = { bodies: [] as TransferInfoInput[] };
  server.use(
    http.put(`${API_URL}/centers/me/transfer-info`, async ({ request }) => {
      const body = (await request.json()) as TransferInfoInput;
      record.bodies.push(body);
      if (failure) {
        return HttpResponse.json(fail(failure.code, failure.message, failure.fields), {
          status: failure.status,
        });
      }
      const value = body.transfer_info.trim();
      const saved: TransferInfo = {
        transfer_info: value === "" ? null : value,
        transfer_info_updated_at: "2026-12-16T09:30:00Z",
      };
      return HttpResponse.json(ok(saved));
    }),
  );
  return record;
}
