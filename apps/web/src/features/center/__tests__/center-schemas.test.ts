import { describe, expect, it } from "vitest";

import { PERMISSION_CATALOG } from "@/test/msw/handlers";

import {
  catalogItemFormSchema,
  catalogItemSchema,
  toCatalogItemPayload,
} from "../schemas/billing-catalog-schemas";
import {
  centerMeSchema,
  renameCenterInputSchema,
  transferAccountInputSchema,
} from "../schemas/center-schemas";
import {
  buildCatalogTabs,
  centerPermissionsSchema,
  groupCatalog,
} from "../schemas/permission-schemas";

describe("centerMeSchema", () => {
  it("parses the owner-shaped GET /centers/me contract", () => {
    const me = centerMeSchema.parse({
      center: { id: "c1", name: "Trung Tâm Bình Minh", is_owner: true },
      members: [
        { id: "t1", full_name: "Cô Lan", phone: "+84901000001", is_owner: true },
        { id: "t2", full_name: "Giáo Viên A", phone: "+84901000002", is_owner: false },
      ],
    });
    if (!("members" in me)) {
      throw new Error("expected the owner shape");
    }
    expect(me.center.is_owner).toBe(true);
    expect(me.members).toHaveLength(2);
    // An API without the transfer account still parses, as "not set".
    expect(me.center.transfer_account).toBeNull();
    expect(me.center.transfer_info_updated_at).toBeNull();
  });

  it("parses the member-shaped GET /centers/me contract", () => {
    const me = centerMeSchema.parse({ center_name: "Trung Tâm Bình Minh" });
    if ("members" in me) {
      throw new Error("expected the member shape");
    }
    expect(me.center_name).toBe("Trung Tâm Bình Minh");
  });

  it("rejects a payload matching neither role shape", () => {
    expect(() => centerMeSchema.parse({ center: { id: "c1", name: "X" } })).toThrow();
    expect(centerMeSchema.safeParse({}).success).toBe(false);
  });
});

describe("renameCenterInputSchema", () => {
  it("trims and requires a non-empty name", () => {
    expect(renameCenterInputSchema.parse({ name: "  Bình Minh  " }).name).toBe("Bình Minh");
    expect(renameCenterInputSchema.safeParse({ name: "   " }).success).toBe(false);
  });
});

describe("transferAccountInputSchema", () => {
  function issues(input: {
    bank_bin: string;
    account_number: string;
    account_holder: string;
  }): Record<string, string> {
    const result = transferAccountInputSchema.safeParse(input);
    if (result.success) {
      return {};
    }
    return Object.fromEntries(result.error.issues.map((i) => [String(i.path[0]), i.message]));
  }

  it("trims, removes spaces from the number, and keeps the holder as typed", () => {
    expect(
      transferAccountInputSchema.parse({
        bank_bin: " 970436 ",
        account_number: " 0123 456 789 ",
        account_holder: "  nguyễn Thị HOA  ",
      }),
    ).toEqual({
      bank_bin: "970436",
      account_number: "0123456789",
      account_holder: "nguyễn Thị HOA",
    });
  });

  it("accepts three empty fields as clearing the account", () => {
    expect(
      transferAccountInputSchema.parse({ bank_bin: "", account_number: "  ", account_holder: " " }),
    ).toEqual({ bank_bin: "", account_number: "", account_holder: "" });
  });

  it("names every missing field of a partial account", () => {
    expect(issues({ bank_bin: "970436", account_number: "", account_holder: "" })).toEqual({
      account_number: "Nhập số tài khoản",
      account_holder: "Nhập tên chủ tài khoản",
    });
    expect(issues({ bank_bin: "", account_number: "", account_holder: "Hoa" })).toEqual({
      bank_bin: "Chọn ngân hàng",
      account_number: "Nhập số tài khoản",
    });
  });

  it("takes 4 to 30 letters or digits as the number", () => {
    const base = { bank_bin: "970436", account_holder: "Hoa" };
    expect(issues({ ...base, account_number: "TCB1" })).toEqual({});
    expect(issues({ ...base, account_number: "1".repeat(30) })).toEqual({});
    for (const bad of ["123", "1".repeat(31), "0123-4567", "0123.4567"]) {
      expect(issues({ ...base, account_number: bad })).toEqual({
        account_number: "Số tài khoản gồm 4–30 chữ hoặc số",
      });
    }
  });

  it("caps the holder at 80 characters on one line", () => {
    const base = { bank_bin: "970436", account_number: "0123456789" };
    expect(issues({ ...base, account_holder: "ă".repeat(80) })).toEqual({});
    expect(issues({ ...base, account_holder: "ă".repeat(81) })).toEqual({
      account_holder: "Tên chủ tài khoản tối đa 80 ký tự",
    });
    for (const broken of ["Hoa\nMai", "Hoa\u2028Mai", "Hoa\tMai", "Hoa\u0085Mai"]) {
      expect(issues({ ...base, account_holder: broken })).toEqual({
        account_holder: "Tên chủ tài khoản chỉ được nằm trên một dòng",
      });
    }
  });
});

describe("centerPermissionsSchema", () => {
  const baseRole = { id: "r1", key: "hoc_vu", name: "Học vụ", permissions: [] };

  it("parses the structured v2 read model with CAS versions", () => {
    const model = centerPermissionsSchema.parse({
      catalog: [
        {
          key: "billing.close",
          label: "Chốt kỳ học phí",
          resource: "billing",
          action: "close",
          kind: "special",
          risk: "high",
          description: "Chốt kỳ học phí — khóa hóa đơn của kỳ.",
        },
      ],
      roles: [{ ...baseRole, assignment_version: 7 }],
      members: [],
      catalog_version: 2,
    });
    expect(model.catalog[0]?.kind).toBe("special");
    expect(model.catalog[0]?.risk).toBe("high");
    expect(model.roles[0]?.assignment_version).toBe(7);
    expect(model.catalog_version).toBe(2);
  });

  it("defaults the structured fields and versions when a rolled-back API omits them", () => {
    const model = centerPermissionsSchema.parse({
      catalog: [{ key: "audit.read", label: "Xem nhật ký hoạt động" }],
      roles: [baseRole],
      members: [
        {
          teacher_id: "t1",
          full_name: "Giáo Viên A",
          role_id: null,
          role_key: "",
          grants: [],
          denies: [],
        },
      ],
    });
    expect(model.catalog[0]?.kind).toBe("crud");
    expect(model.catalog[0]?.risk).toBe("low");
    // Version 0 is the API's "skip the CAS check" sentinel.
    expect(model.catalog_version).toBe(0);
    expect(model.roles[0]?.assignment_version).toBe(0);
    expect(model.members[0]?.assignment_version).toBe(0);
  });

  it("falls back to high risk for an unknown risk grade from a newer API", () => {
    const model = centerPermissionsSchema.parse({
      catalog: [{ key: "x.y", label: "X", kind: "weird", risk: "critical" }],
      roles: [],
      members: [],
      catalog_version: 3,
    });
    // Over-warning is the safe direction; unknown kind degrades to crud.
    expect(model.catalog[0]?.risk).toBe("high");
    expect(model.catalog[0]?.kind).toBe("crud");
  });
});

describe("groupCatalog", () => {
  it("groups by resource preserving registry order with Vietnamese headings", () => {
    const groups = groupCatalog(
      centerPermissionsSchema.parse({
        catalog: [
          { key: "classes.create", label: "Tạo lớp học", resource: "classes", action: "create" },
          {
            key: "classes.view_all",
            label: "Xem mọi lớp học",
            resource: "classes",
            action: "view_all",
            kind: "scope",
            risk: "high",
          },
          {
            key: "billing.close",
            label: "Chốt kỳ học phí",
            resource: "billing",
            action: "close",
            kind: "special",
            risk: "high",
          },
        ],
        roles: [],
        members: [],
        catalog_version: 2,
      }).catalog,
    );
    expect(groups.map((g) => g.label)).toEqual(["Lớp học", "Học phí"]);
    expect(groups[0]?.entries.map((e) => e.key)).toEqual(["classes.create", "classes.view_all"]);
  });
});

describe("buildCatalogTabs", () => {
  it("pins one tab per business resource and the exact admin fold", () => {
    // Against the mirrored full catalog: if the API grows or renames an
    // admin resource, this fails instead of a stub tab silently appearing.
    const catalog = centerPermissionsSchema.parse({
      catalog: PERMISSION_CATALOG,
      roles: [],
      members: [],
      catalog_version: 2,
    }).catalog;
    const tabs = buildCatalogTabs(catalog);

    expect(tabs.map((tab) => tab.label)).toEqual([
      "Lớp học",
      "Lịch học",
      "Liên hệ",
      "Học viên",
      "Ghi danh",
      "Buổi học",
      "Điểm danh",
      "Điểm số",
      "Giảng dạy",
      "Học phí",
      "Thanh toán",
      "Sao kê",
      "Thông báo",
      "Công việc",
      "Kho học liệu",
      "Khóa học",
      "Lộ trình học",
      "Chat lớp",
      "Quản trị",
    ]);
    expect(tabs.at(-1)?.groups.map((group) => group.resource)).toEqual([
      "reports",
      "members",
      "center",
      "invitations",
      "audit",
      "imports",
      "dashboard",
    ]);
  });

  it("keeps an unknown resource from a newer API as its own tab", () => {
    const tabs = buildCatalogTabs([
      centerPermissionsSchema.parse({
        catalog: [{ key: "exports.run", label: "Xuất dữ liệu", resource: "exports" }],
        roles: [],
        members: [],
      }).catalog[0]!,
    ]);
    expect(tabs.map((tab) => tab.label)).toEqual(["exports"]);
  });
});

describe("catalogItemSchema", () => {
  it("parses an other charge and a refund reason with a null price", () => {
    const base = { created_at: "2026-12-01T03:00:00Z", updated_at: "2026-12-01T03:00:00Z" };
    expect(
      catalogItemSchema.parse({
        ...base,
        id: "i1",
        kind: "other_charge",
        name: "Giáo trình",
        default_amount: 150000,
      }).default_amount,
    ).toBe(150000);
    expect(
      catalogItemSchema.parse({
        ...base,
        id: "i2",
        kind: "refund_reason",
        name: "Chuyển trường",
        default_amount: null,
      }).default_amount,
    ).toBeNull();
  });

  it("rejects an unknown kind", () => {
    expect(
      catalogItemSchema.safeParse({
        id: "i1",
        kind: "discount",
        name: "Giảm",
        default_amount: null,
        created_at: "x",
        updated_at: "x",
      }).success,
    ).toBe(false);
  });
});

describe("catalogItemFormSchema", () => {
  it("requires a non-blank name of at most 100 characters", () => {
    const schema = catalogItemFormSchema("refund_reason");
    expect(schema.safeParse({ name: "   ", default_amount: 0 }).success).toBe(false);
    expect(schema.safeParse({ name: "a".repeat(101), default_amount: 0 }).success).toBe(false);
    expect(schema.parse({ name: `  ${"a".repeat(100)}  `, default_amount: 0 }).name).toHaveLength(
      100,
    );
  });

  it("requires a price above 0 for an other charge only", () => {
    const charge = catalogItemFormSchema("other_charge");
    const zero = charge.safeParse({ name: "Sách", default_amount: 0 });
    expect(zero.success).toBe(false);
    expect(zero.error?.issues[0]?.path).toEqual(["default_amount"]);
    expect(charge.safeParse({ name: "Sách", default_amount: 120000 }).success).toBe(true);
    expect(
      catalogItemFormSchema("refund_reason").safeParse({ name: "Ốm dài ngày", default_amount: 0 })
        .success,
    ).toBe(true);
  });
});

describe("toCatalogItemPayload", () => {
  it("sends the price for an other charge and null for a refund reason", () => {
    expect(toCatalogItemPayload("other_charge", { name: "Sách", default_amount: 120000 })).toEqual({
      name: "Sách",
      default_amount: 120000,
    });
    expect(toCatalogItemPayload("refund_reason", { name: "Ốm", default_amount: 5000 })).toEqual({
      name: "Ốm",
      default_amount: null,
    });
  });
});
