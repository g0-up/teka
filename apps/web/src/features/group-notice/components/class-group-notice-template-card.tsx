import { useState } from "react";

import { HvButton, HvCard, HvConfirmDialog, HvStateBlock, hvToast } from "@/components/hv";
import { apiErrorMessage } from "@/lib/api/errors";

import {
  useClassTemplate,
  useResetClassTemplate,
  useSaveClassTemplate,
} from "../hooks/use-group-notice-templates";
import { LEVEL_LABELS, MODEL_LABELS } from "../lib/group-notice-copy";
import type { TuitionModel } from "../schemas/group-notice-schemas";

import { GroupNoticeTemplateEditor } from "./group-notice-template-editor";

interface ClassGroupNoticeTemplateCardProps {
  classId: string;
  /** The class's billing model now; the card edits that model's template. */
  model: TuitionModel;
}

/**
 * The class's own group notice template for its current billing model, on
 * the tuition tab. Render it for the owner only; the API refuses everyone
 * else. The preview uses the class's latest cycle or month.
 */
export function ClassGroupNoticeTemplateCard({
  classId,
  model,
}: ClassGroupNoticeTemplateCardProps) {
  const template = useClassTemplate(classId, model);
  const save = useSaveClassTemplate(classId);
  const reset = useResetClassTemplate(classId);
  const [confirmReset, setConfirmReset] = useState(false);

  function handleReset() {
    reset.mutate(undefined, {
      onSuccess: () => hvToast("Lớp đã dùng lại mẫu của trung tâm", { variant: "success" }),
      onError: (error) =>
        hvToast(apiErrorMessage(error, "Không đổi được mẫu. Thử lại sau."), { variant: "danger" }),
      onSettled: () => setConfirmReset(false),
    });
  }

  return (
    <HvCard as="section" aria-label="Mẫu tin nhóm Zalo của lớp">
      <h2 className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
        Mẫu tin nhóm Zalo
      </h2>
      <div className="mt-3 flex flex-col gap-3">
        {template.isPending ? (
          <HvStateBlock state="loading" compact title="Đang tải mẫu tin…" />
        ) : template.isError ? (
          <HvStateBlock
            state="error"
            compact
            title="Không tải được mẫu tin"
            onRetry={() => void template.refetch()}
          />
        ) : (
          <>
            <p className="text-[length:var(--text-xs)] text-ink-500">
              {LEVEL_LABELS[template.data.level]} · {MODEL_LABELS[template.data.model]}
            </p>
            <GroupNoticeTemplateEditor
              // A save or a reset replaces the body that applies; the draft starts over from it.
              key={`${template.data.level}|${template.data.stored?.updated_at ?? ""}|${template.data.body}`}
              label="Mẫu tin của lớp"
              initialBody={template.data.body}
              maxUnits={template.data.max_units}
              catalog={template.data.catalog}
              previewClassId={classId}
              onSave={(body) => save.mutateAsync(body)}
              saving={save.isPending}
              actions={
                template.data.level === "class" ? (
                  <HvButton
                    type="button"
                    size="sm"
                    variant="ghost"
                    disabled={reset.isPending}
                    onClick={() => setConfirmReset(true)}
                  >
                    Dùng mẫu của trung tâm
                  </HvButton>
                ) : null
              }
            />
          </>
        )}
      </div>
      <HvConfirmDialog
        open={confirmReset}
        onOpenChange={setConfirmReset}
        title="Dùng mẫu của trung tâm?"
        description="Mẫu riêng của lớp bị xoá; lớp dùng lại mẫu chung của trung tâm."
        confirmLabel="Dùng mẫu của trung tâm"
        pending={reset.isPending}
        onConfirm={handleReset}
      />
    </HvCard>
  );
}
