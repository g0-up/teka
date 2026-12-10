import { hvTableClasses } from "@/components/hv";
import { cn } from "@/lib/utils";

import { materialFormatLabel, materialKindIcon, materialKindLabel } from "../lib/library-labels";
import type { TemplateVersion } from "../schemas/library-schemas";
import { VersionResourceTab } from "./version-resource-tab";

const bodyCell = hvTableClasses.cell();

const columns = ["Loại", "Tài liệu", "Định dạng"] as const;

/** Read-only roll-up of every learning material used by the version's lessons, deduped, with usage counts. */
export function VersionMaterialsTab({ version }: { version: TemplateVersion }) {
  return (
    <VersionResourceTab
      version={version}
      noun="tài liệu"
      searchPlaceholder="Tìm tài liệu theo tên…"
      itemsOf={(lesson) => lesson.materials}
      searchFields={(material) => [material.title]}
      columns={columns}
      renderCells={(material) => {
        const Icon = materialKindIcon[material.kind];
        return (
          <>
            <td className={bodyCell}>
              <span className="inline-flex items-center gap-1.5 text-ink-700">
                <Icon aria-hidden="true" className="size-4" />
                {materialKindLabel[material.kind]}
              </span>
            </td>
            <td className={cn(bodyCell, "font-bold text-ink-900")}>
              {material.url ? (
                <a
                  href={material.url}
                  target="_blank"
                  rel="noreferrer"
                  className="hover:text-mint-600"
                >
                  {material.title}
                </a>
              ) : (
                material.title
              )}
            </td>
            <td className={cn(bodyCell, "text-ink-700")}>{materialFormatLabel(material.url)}</td>
          </>
        );
      }}
    />
  );
}
