import { useState } from "react";

import { HvBadge, HvConfirmDialog, hvTableClasses, hvToast } from "@/components/hv";
import { apiErrorMessage } from "@/lib/api/errors";
import { cn } from "@/lib/utils";

import { useBankFilters } from "../hooks/use-bank-filters";
import { useDeleteMaterial, useMaterialsList, useSetMaterialStatus } from "../hooks/use-library";
import {
  materialFormatLabel,
  materialKindIcon,
  materialKindLabel,
  usageLabel,
} from "../lib/library-labels";
import type { Material } from "../schemas/library-schemas";
import { MaterialDialog } from "./material-dialog";
import { BankRowActions, ResourceBank } from "./resource-bank";

const bodyCell = hvTableClasses.cell();

const columns = ["Loại", "Tiêu đề", "Định dạng", "Dùng trong", "Trạng thái"] as const;

const copy = {
  noun: "học liệu",
  searchPlaceholder: "Tìm theo tên…",
  addLabel: "Thêm học liệu",
  emptyCreateHint: "Thêm học liệu đầu tiên bằng nút Thêm học liệu.",
  tableLabel: "Bảng ngân hàng tài liệu",
};

/**
 * The center's content bank: search, a status filter, and per-row edit,
 * stop/activate, and delete. Deletion stays refused (409) while an active
 * version's lesson still links the item — the row keeps the button visible
 * but disabled so the reason (usage count) is legible without a failed call.
 */
export function MaterialsBank({ canEdit }: { canEdit: boolean }) {
  const filters = useBankFilters();
  const list = useMaterialsList({ ...filters.params, per_page: 100, sort: "title" });
  const remove = useDeleteMaterial();
  const setStatus = useSetMaterialStatus();
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<Material | null>(null);
  const [deleting, setDeleting] = useState<Material | null>(null);

  function toggleStatus(material: Material) {
    setStatus.mutate(
      { id: material.id, active: !material.active },
      {
        onSuccess: () => hvToast(material.active ? "Đã ngừng học liệu" : "Đã kích hoạt học liệu"),
        onError: (error) =>
          hvToast(apiErrorMessage(error, "Không đổi được trạng thái học liệu."), {
            variant: "danger",
          }),
      },
    );
  }

  return (
    <>
      <ResourceBank
        copy={copy}
        columns={columns}
        filters={filters}
        list={list}
        canEdit={canEdit}
        onAdd={() => setCreating(true)}
        footnote={
          <p className="text-[length:var(--text-xs)] text-ink-500">
            Không xoá cứng nội dung còn được phiên bản đang hoạt động tham chiếu — chỉ ngừng hoạt
            động. Cờ &quot;chia sẻ cho học viên&quot; nằm ở từng buổi, không nằm ở file.
          </p>
        }
      >
        {(rows) =>
          rows.map((material) => {
            const Icon = materialKindIcon[material.kind];
            return (
              <tr key={material.id} className="transition-colors hover:bg-cream-100">
                <td className={bodyCell}>
                  <span className="inline-flex items-center gap-1.5 text-ink-700">
                    <Icon className="size-4 text-ink-400" aria-hidden="true" />
                    {materialKindLabel[material.kind]}
                  </span>
                </td>
                <td className={cn(bodyCell, "font-extrabold text-ink-900")}>
                  {material.title}
                  {material.description ? (
                    <p className="mt-0.5 line-clamp-2 text-[length:var(--text-xs)] font-medium text-ink-500">
                      {material.description}
                    </p>
                  ) : null}
                </td>
                <td className={cn(bodyCell, "text-ink-700")}>
                  {materialFormatLabel(material.url)}
                </td>
                <td className={cn(bodyCell, "text-ink-500")}>{usageLabel(material)}</td>
                <td className={bodyCell}>
                  <HvBadge variant={material.active ? "success" : "neutral"} size="sm" dot>
                    {material.active ? "Hoạt động" : "Ngừng"}
                  </HvBadge>
                </td>
                {canEdit ? (
                  <BankRowActions
                    item={material}
                    inUseHint="Học liệu đang gắn vào buổi học mẫu, ngừng hoạt động thay vì xoá."
                    statusPending={setStatus.isPending}
                    onEdit={() => setEditing(material)}
                    onToggleStatus={() => toggleStatus(material)}
                    onDelete={() => setDeleting(material)}
                  />
                ) : null}
              </tr>
            );
          })
        }
      </ResourceBank>

      {canEdit ? (
        <>
          <MaterialDialog
            mode="create"
            open={creating}
            onOpenChange={setCreating}
            onCreated={() => hvToast("Đã tạo học liệu")}
          />
          {editing ? (
            <MaterialDialog
              mode="edit"
              material={editing}
              open
              onOpenChange={(open) => {
                if (!open) setEditing(null);
              }}
              onSaved={() => hvToast("Đã lưu thay đổi")}
            />
          ) : null}
          <HvConfirmDialog
            open={deleting !== null}
            onOpenChange={(open) => {
              if (!open) setDeleting(null);
            }}
            title={`Xoá học liệu "${deleting?.title ?? ""}"?`}
            description="Học liệu đang gắn vào một buổi học mẫu sẽ không xoá được."
            confirmLabel="Xoá học liệu"
            tone="danger"
            pending={remove.isPending}
            onConfirm={() => {
              if (!deleting) return;
              remove.mutate(deleting.id, {
                onSuccess: () => {
                  setDeleting(null);
                  hvToast("Đã xoá học liệu");
                },
                onError: (error) => {
                  setDeleting(null);
                  hvToast(apiErrorMessage(error, "Không xoá được học liệu."), {
                    variant: "danger",
                  });
                },
              });
            }}
          />
        </>
      ) : null}
    </>
  );
}
