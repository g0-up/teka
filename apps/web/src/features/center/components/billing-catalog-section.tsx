import { useEffect, useRef, useState, type ReactNode } from "react";
import { useLocation } from "react-router";

import { HvConfirmDialog, HvStateBlock, hvToast } from "@/components/hv";

import { useBillingCatalog, useDeleteCatalogItem } from "../hooks/use-billing-catalog";
import type { CatalogItem, CatalogKind } from "../schemas/billing-catalog-schemas";
import { CatalogCard } from "./catalog-card";
import { CatalogItemDialog } from "./catalog-item-dialog";

/** Fragment other pages link to (`/center#danh-muc-hoc-phi`). */
const BILLING_CATALOG_ANCHOR = "danh-muc-hoc-phi";

type EditorState = { kind: CatalogKind; item?: CatalogItem } | null;

const DELETE_COPY: Record<CatalogKind, { title: string; description: string; done: string }> = {
  other_charge: {
    title: "Xoá khoản thu khác",
    description:
      "Khoản thu sẽ không còn để chọn khi lập hoá đơn. Hoá đơn đã ghi khoản này giữ nguyên tên và số tiền.",
    done: "Đã xoá khoản thu khác",
  },
  refund_reason: {
    title: "Xoá lý do hoàn tiền",
    description:
      "Lý do sẽ không còn để chọn khi hoàn tiền. Các lần hoàn tiền đã ghi giữ nguyên lý do cũ.",
    done: "Đã xoá lý do hoàn tiền",
  },
};

/**
 * "Danh mục học phí" on the center page, for the owner only (the page mounts
 * it in its owner branch, and the API refuses every write from anyone else):
 * the other charges a cycle invoice picks from, and the refund reasons that
 * allow a refund. History never depends on these lists — what was recorded
 * keeps its own name — so deleting an item only removes it from future picks.
 */
export function BillingCatalogSection() {
  const { data, isPending, isError, refetch } = useBillingCatalog();
  const deleteMutation = useDeleteCatalogItem();
  const [editor, setEditor] = useState<EditorState>(null);
  const [deleteTarget, setDeleteTarget] = useState<CatalogItem | null>(null);
  const sectionRef = useRef<HTMLElement>(null);
  const { hash } = useLocation();

  // The page renders after its own data loads, too late for the browser's
  // native fragment scroll, so a link to the anchor is honored on mount.
  useEffect(() => {
    if (hash === `#${BILLING_CATALOG_ANCHOR}`) {
      sectionRef.current?.scrollIntoView({ block: "start" });
    }
  }, [hash]);

  function confirmDelete(item: CatalogItem) {
    deleteMutation.mutate(item.id, {
      onSuccess: () => {
        hvToast(DELETE_COPY[item.kind].done, { variant: "success" });
        setDeleteTarget(null);
      },
      onError: () => {
        hvToast("Có lỗi xảy ra, thử lại sau", { variant: "danger" });
      },
    });
  }

  let body: ReactNode;
  if (isPending) {
    body = <HvStateBlock state="loading" compact title="Đang tải danh mục học phí…" />;
  } else if (isError) {
    body = (
      <HvStateBlock
        state="error"
        compact
        title="Không tải được danh mục học phí"
        description="Kiểm tra kết nối rồi thử lại."
        onRetry={() => void refetch()}
      />
    );
  } else {
    const charges = data.filter((item) => item.kind === "other_charge");
    const reasons = data.filter((item) => item.kind === "refund_reason");
    body = (
      <div className="grid gap-4 md:grid-cols-2">
        <CatalogCard
          title="Khoản thu khác"
          addLabel="Thêm khoản thu khác"
          emptyTitle="Chưa có khoản thu khác"
          emptyDescription="Thêm các khoản ngoài học phí như sách, vở, đồng phục để chọn nhanh khi lập hoá đơn đợt. Giá mặc định sửa được trên từng hoá đơn."
          items={charges}
          onAdd={() => setEditor({ kind: "other_charge" })}
          onEdit={(item) => setEditor({ kind: item.kind, item })}
          onDelete={setDeleteTarget}
        />
        <CatalogCard
          title="Lý do hoàn tiền"
          addLabel="Thêm lý do hoàn tiền"
          emptyTitle="Chưa có lý do hoàn tiền"
          emptyDescription="Khi học sinh nghỉ giữa đợt, chỉ những lý do trong danh sách này mới được hoàn tiền các buổi còn lại."
          items={reasons}
          onAdd={() => setEditor({ kind: "refund_reason" })}
          onEdit={(item) => setEditor({ kind: item.kind, item })}
          onDelete={setDeleteTarget}
        />
      </div>
    );
  }

  return (
    <section
      ref={sectionRef}
      id={BILLING_CATALOG_ANCHOR}
      aria-labelledby={`${BILLING_CATALOG_ANCHOR}-title`}
      className="scroll-mt-20"
    >
      <h2
        id={`${BILLING_CATALOG_ANCHOR}-title`}
        className="font-display text-[length:var(--text-md)] font-extrabold text-ink-900"
      >
        Danh mục học phí
      </h2>
      <p className="mt-1 mb-3 text-[length:var(--text-xs)] text-ink-500">
        Danh sách dùng chung cho cả trung tâm khi lập hoá đơn đợt và khi hoàn tiền.
      </p>
      {body}

      {editor ? (
        <CatalogItemDialog
          kind={editor.kind}
          item={editor.item}
          onOpenChange={(open) => {
            if (!open) setEditor(null);
          }}
        />
      ) : null}
      {deleteTarget ? (
        <HvConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setDeleteTarget(null);
          }}
          tone="danger"
          title={`${DELETE_COPY[deleteTarget.kind].title} "${deleteTarget.name}"?`}
          description={DELETE_COPY[deleteTarget.kind].description}
          confirmLabel="Xoá"
          pending={deleteMutation.isPending}
          onConfirm={() => confirmDelete(deleteTarget)}
        />
      ) : null}
    </section>
  );
}
