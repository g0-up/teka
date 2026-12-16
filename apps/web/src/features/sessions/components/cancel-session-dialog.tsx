import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, type ReactNode } from "react";
import { useForm } from "react-hook-form";

import { HvButton, HvModal } from "@/components/hv";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { textareaClassName } from "@/lib/forms/textarea-class";
import { useApiFormErrors } from "@/lib/forms/use-api-form-errors";

import { useCancelSession, type CancelSessionTarget } from "../hooks/use-cancel-session";
import { cancelSessionInputSchema, type CancelSessionInput } from "../schemas/sessions-schemas";

export interface CancelSessionDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** A session on file, or a projected date of the class calendar with no session row yet. */
  target: CancelSessionTarget;
  /** Extra context under the title, e.g. which date and what the cancel does to a cycle. */
  description?: ReactNode;
  onCancelled?: () => void;
}

/** Cancelling bills nobody for the session; on a cycle class the cycle moves one session later. */
export function CancelSessionDialog({
  open,
  onOpenChange,
  target,
  description,
  onCancelled,
}: CancelSessionDialogProps) {
  const form = useForm<CancelSessionInput>({
    resolver: zodResolver(cancelSessionInputSchema),
    defaultValues: { reason: "" },
  });
  const cancelMutation = useCancelSession(target);
  const handleApiError = useApiFormErrors(form);

  useEffect(() => {
    if (open) {
      form.reset({ reason: "" });
    }
    // form is stable from react-hook-form and not a meaningful dependency here.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const onSubmit = form.handleSubmit((values) => {
    cancelMutation.mutate(values, {
      onSuccess: () => {
        onOpenChange(false);
        onCancelled?.();
      },
      onError: handleApiError,
    });
  });

  const { errors } = form.formState;

  return (
    <HvModal
      open={open}
      onOpenChange={onOpenChange}
      title="Huỷ buổi học"
      description={description}
      footer={
        <>
          <HvButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            Đóng
          </HvButton>
          <HvButton
            type="submit"
            form="cancel-session-form"
            variant="danger"
            disabled={cancelMutation.isPending}
          >
            {cancelMutation.isPending ? "Đang huỷ…" : "Xác nhận huỷ"}
          </HvButton>
        </>
      }
    >
      <form id="cancel-session-form" onSubmit={(event) => void onSubmit(event)} noValidate>
        <FieldGroup>
          <p className="text-[length:var(--text-xs)] text-ink-500">
            Buổi học bị huỷ sẽ không tính tiền cho học sinh nào.
          </p>
          <Field data-invalid={Boolean(errors.reason)}>
            <FieldLabel htmlFor="cancel-reason">Lý do huỷ</FieldLabel>
            <textarea
              id="cancel-reason"
              aria-invalid={Boolean(errors.reason)}
              className={textareaClassName}
              {...form.register("reason")}
            />
            <FieldError errors={[errors.reason]} />
          </Field>
          <FieldError errors={[errors.root]} />
        </FieldGroup>
      </form>
    </HvModal>
  );
}
