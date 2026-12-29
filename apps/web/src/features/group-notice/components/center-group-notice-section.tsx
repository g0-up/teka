import { useState } from "react";

import {
  HvButton,
  HvCard,
  HvConfirmDialog,
  HvSegmented,
  HvSelect,
  HvStateBlock,
  HvTabPanel,
  hvToast,
} from "@/components/hv";
import { apiErrorMessage } from "@/lib/api/errors";
import { formatDateTime } from "@/lib/utils";

import {
  useActiveClassesOfModel,
  useCenterTemplates,
  useResetCenterTemplate,
  useSaveCenterTemplate,
} from "../hooks/use-group-notice-templates";
import { MODEL_LABELS } from "../lib/group-notice-copy";
import {
  tuitionModels,
  type ModelTemplates,
  type TuitionModel,
} from "../schemas/group-notice-schemas";

import { GroupNoticeTemplateEditor } from "./group-notice-template-editor";
import { MonthlyDueDaySelect } from "./monthly-due-day-select";

const TAB_ID = "group-notice-model";

const TAB_OPTIONS = tuitionModels.map((model) => ({ value: model, label: MODEL_LABELS[model] }));

/**
 * "Mẫu tin nhóm Zalo" on the Cấu hình học phí page: the template every class of a
 * billing model uses unless it has its own, and the per-session due day.
 * Render it for the owner only; the API refuses everyone else.
 */
export function CenterGroupNoticeSection() {
  const templates = useCenterTemplates();
  const [model, setModel] = useState<TuitionModel>("cycle");

  return (
    <HvCard as="section" aria-label="Mẫu tin nhóm Zalo">
      <p className="font-display text-[length:var(--text-md)] font-bold text-ink-900">
        Mẫu tin nhóm Zalo
      </p>
      <p className="mt-1 text-[length:var(--text-xs)] text-ink-500">
        Nội dung thông báo học phí gửi vào nhóm Zalo của lớp. Lớp có mẫu riêng thì dùng mẫu của lớp.
      </p>
      <div className="mt-3 flex flex-col gap-4">
        {templates.isPending ? (
          <HvStateBlock state="loading" compact title="Đang tải mẫu tin…" />
        ) : templates.isError ? (
          <HvStateBlock
            state="error"
            compact
            title="Không tải được mẫu tin"
            onRetry={() => void templates.refetch()}
          />
        ) : (
          <>
            <HvSegmented
              variant="tabs"
              idBase={TAB_ID}
              aria-label="Cách tính học phí"
              options={TAB_OPTIONS}
              value={model}
              onValueChange={setModel}
            />
            <HvTabPanel idBase={TAB_ID} value={model} className="flex flex-col gap-4">
              {model === "per_session" ? (
                <MonthlyDueDaySelect value={templates.data.monthly_due_day} />
              ) : null}
              <ModelTemplateEditor
                key={model}
                templates={templates.data[model]}
                maxUnits={templates.data.max_units}
              />
            </HvTabPanel>
          </>
        )}
      </div>
    </HvCard>
  );
}

interface ModelTemplateEditorProps {
  templates: ModelTemplates;
  maxUnits: number;
}

function ModelTemplateEditor({ templates, maxUnits }: ModelTemplateEditorProps) {
  const { model, template } = templates;
  const save = useSaveCenterTemplate(model);
  const reset = useResetCenterTemplate(model);
  const classes = useActiveClassesOfModel(model);
  const [picked, setPicked] = useState<string | null>(null);
  const [confirmReset, setConfirmReset] = useState(false);

  const options = (classes.data ?? []).map((item) => ({ value: item.id, label: item.name }));
  const previewClassId =
    picked !== null && options.some((option) => option.value === picked)
      ? picked
      : (options[0]?.value ?? null);
  const body = template?.body ?? templates.default;

  function handleReset() {
    reset.mutate(undefined, {
      onSuccess: () => hvToast("Đã khôi phục mẫu mặc định", { variant: "success" }),
      onError: (error) =>
        hvToast(apiErrorMessage(error, "Không khôi phục được mẫu. Thử lại sau."), {
          variant: "danger",
        }),
      onSettled: () => setConfirmReset(false),
    });
  }

  return (
    <>
      <p className="text-[length:var(--text-xs)] text-ink-500">
        {template
          ? `Mẫu của trung tâm, cập nhật lúc ${formatDateTime(template.updated_at)}.`
          : "Đang dùng mẫu mặc định."}
      </p>
      <GroupNoticeTemplateEditor
        // A save or a reset replaces the stored body; the draft starts over from it.
        key={`${template?.updated_at ?? "default"}|${body}`}
        label={`Mẫu tin cho ${MODEL_LABELS[model].toLowerCase()}`}
        initialBody={body}
        maxUnits={maxUnits}
        catalog={templates.catalog}
        previewClassId={previewClassId}
        previewControls={
          options.length > 0 ? (
            <HvSelect
              options={options}
              value={previewClassId ?? ""}
              onValueChange={setPicked}
              sheetTitle="Xem trước với lớp"
              aria-label="Xem trước với lớp"
              searchNoun="lớp"
            />
          ) : null
        }
        previewEmpty={
          classes.isPending ? (
            <p role="status" className="text-[length:var(--text-xs)] text-ink-500">
              Đang tải danh sách lớp…
            </p>
          ) : classes.isError ? (
            <HvStateBlock
              state="error"
              compact
              title="Không tải được danh sách lớp để xem trước"
              onRetry={() => void classes.refetch()}
            />
          ) : (
            <p className="text-[length:var(--text-xs)] text-ink-500">
              Chưa có {MODEL_LABELS[model].toLowerCase()} nào đang học để xem trước.
            </p>
          )
        }
        onSave={(next) => save.mutateAsync(next)}
        saving={save.isPending}
        actions={
          <HvButton
            type="button"
            size="sm"
            variant="ghost"
            disabled={template === null || reset.isPending}
            onClick={() => setConfirmReset(true)}
          >
            Khôi phục mẫu mặc định
          </HvButton>
        }
      />
      <HvConfirmDialog
        open={confirmReset}
        onOpenChange={setConfirmReset}
        title="Khôi phục mẫu mặc định?"
        description="Mẫu của trung tâm bị xoá; các lớp không có mẫu riêng sẽ dùng lại mẫu mặc định."
        confirmLabel="Khôi phục"
        tone="danger"
        pending={reset.isPending}
        onConfirm={handleReset}
      />
    </>
  );
}
