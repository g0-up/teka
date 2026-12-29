import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";

import { HvButton, HvConfirmDialog, HvModal, HvNotice, hvToast } from "@/components/hv";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { invoiceErrorMessage, useDiscardInvoice } from "@/features/billing";
import { useCenterContext } from "@/features/center";
import {
  cycleErrorMessage,
  emptyRefundFields,
  RefundFields,
  refundDraftInvoiceId,
  toCreateRefundInput,
  useCreateRefund,
  useRefundPreview,
  useRefundReasons,
  validateRefundFields,
  type RefundFieldErrors,
  type RefundFieldsValue,
  type RefundPreview,
} from "@/features/tuition";
import { ApiError } from "@/lib/api/errors";
import { cn, localTodayIso } from "@/lib/utils";

import { useClass } from "../hooks/use-classes";
import { useEndEnrollment } from "../hooks/use-enrollments";
import {
  endEnrollmentInputSchema,
  type EndEnrollmentInput,
  type Enrollment,
} from "../schemas/roster-schemas";

export interface EndEnrollmentDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  enrollment: Enrollment;
  onSuccess?: (enrollment: Enrollment) => void;
}

type RefundChoice = "refund" | "plain";

const REFUND_FIELD_KEYS = ["reason_item_id", "amount", "note"] as const;
const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/;

/**
 * `POST /enrollments/:id/end`. Fee calculation still runs through the last
 * attended session and any existing debt on the student is left untouched —
 * ending an enrollment never writes off a balance.
 *
 * In a class billed by cycle the dialog asks whether to refund. The owner
 * may answer yes: `POST /enrollments/:id/refund` then ends the enrollment,
 * reduces the cycle invoice and records any payout in one write. Anyone else
 * reads that only the owner refunds and ends the enrollment as before.
 */
export function EndEnrollmentDialog({
  open,
  onOpenChange,
  enrollment,
  onSuccess,
}: EndEnrollmentDialogProps) {
  const form = useForm<EndEnrollmentInput>({
    resolver: zodResolver(endEnrollmentInputSchema(enrollment.started_on)),
    defaultValues: { ended_on: localTodayIso() },
  });
  const { isOwner } = useCenterContext();
  // A class that cannot be read falls back to the plain end, as before.
  const classQuery = useClass(enrollment.class_id);
  const cycleClass = classQuery.data?.tuition.model === "cycle";
  const [choice, setChoice] = useState<RefundChoice | null>(null);
  const [choiceError, setChoiceError] = useState<string | null>(null);
  const [refund, setRefund] = useState<RefundFieldsValue>(emptyRefundFields);
  const [refundErrors, setRefundErrors] = useState<RefundFieldErrors>({});

  const refunding = cycleClass && isOwner && choice === "refund";
  const endedOn = useWatch({ control: form.control, name: "ended_on" }) ?? "";
  const previewDate = refunding ? previewEndedOn(endedOn, enrollment.started_on) : null;
  const preview = useRefundPreview(enrollment.id, previewDate);
  const reasons = useRefundReasons(refunding);

  const endMutation = useEndEnrollment();
  const refundMutation = useCreateRefund(enrollment.id);
  const pending = endMutation.isPending || refundMutation.isPending;
  const { errors } = form.formState;

  // The preview on screen must be the one for the date in the field, not a
  // previous date's kept while the new one loads.
  const currentPreview =
    refunding &&
    preview.data &&
    !preview.isPlaceholderData &&
    !preview.isFetching &&
    (previewDate === "" || preview.data.ended_on === previewDate)
      ? preview.data
      : undefined;

  function finish(ended: Enrollment, message: string) {
    hvToast(message, { variant: "success" });
    onOpenChange(false);
    onSuccess?.(ended);
  }

  function submitRefund(previewData: RefundPreview) {
    const fieldErrors = validateRefundFields(refund, previewData);
    setRefundErrors(fieldErrors);
    if (Object.keys(fieldErrors).length > 0) return;
    refundMutation.mutate(toCreateRefundInput(refund, previewData), {
      onSuccess: (result) =>
        finish(
          { ...enrollment, ended_on: result.refund.ended_on },
          "Đã kết thúc ghi danh và ghi khoản hoàn.",
        ),
      onError: (error) => {
        if (error instanceof ApiError && error.fields) {
          const serverErrors: RefundFieldErrors = {};
          for (const key of REFUND_FIELD_KEYS) {
            const message = error.fields[key];
            if (message) serverErrors[key] = message;
          }
          setRefundErrors(serverErrors);
          if (error.fields.ended_on) {
            form.setError("ended_on", { type: "server", message: error.fields.ended_on });
          }
          if (Object.keys(serverErrors).length > 0 || error.fields.ended_on) return;
        }
        form.setError("root", {
          type: "server",
          message: cycleErrorMessage(error, "Không ghi được khoản hoàn"),
        });
      },
    });
  }

  const onSubmit = form.handleSubmit((values) => {
    if (cycleClass && isOwner && choice === null) {
      setChoiceError("Chọn có hoàn học phí hay không");
      return;
    }
    if (refunding) {
      if (currentPreview) submitRefund(currentPreview);
      return;
    }
    // An empty string means "clear the field", which server-side means
    // "use today" — distinct from omitting the key entirely, so this can't
    // be a plain `??` fallback.
    const endedOnInput = values.ended_on === "" ? undefined : values.ended_on;
    endMutation.mutate(
      { id: enrollment.id, endedOn: endedOnInput },
      {
        onSuccess: (result) => {
          onOpenChange(false);
          onSuccess?.(result);
        },
        onError: (error) => {
          form.setError("root", {
            type: "server",
            message: error instanceof Error ? error.message : "Không thể kết thúc ghi danh",
          });
        },
      },
    );
  });

  const submitBlocked = classQuery.isPending || (refunding && currentPreview === undefined);

  return (
    <HvModal
      open={open}
      onOpenChange={onOpenChange}
      title="Kết thúc ghi danh"
      size={refunding ? "lg" : "md"}
      stickyFooter={refunding}
      footer={
        <>
          <HvButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            Huỷ
          </HvButton>
          <HvButton
            type="submit"
            form="end-enrollment-form"
            variant="danger"
            disabled={pending || submitBlocked}
          >
            {pending ? "Đang lưu…" : refunding ? "Kết thúc và hoàn tiền" : "Kết thúc"}
          </HvButton>
        </>
      }
    >
      <p className="mb-4">
        {cycleClass
          ? "Lớp thu học phí theo đợt: phiếu của đợt đang chạy giữ nguyên nếu không hoàn. Nợ cũ (nếu có) vẫn được giữ."
          : "Học phí được tính tới buổi cuối cùng. Nợ cũ (nếu có) vẫn được giữ."}
      </p>
      <form id="end-enrollment-form" onSubmit={(event) => void onSubmit(event)} noValidate>
        <FieldGroup>
          <Field data-invalid={Boolean(errors.ended_on)}>
            <FieldLabel htmlFor="end-enrollment-date">Ngày kết thúc</FieldLabel>
            <Input
              id="end-enrollment-date"
              type="date"
              aria-invalid={Boolean(errors.ended_on)}
              {...form.register("ended_on")}
            />
            <FieldError errors={[errors.ended_on]} />
          </Field>

          {cycleClass ? (
            <fieldset className="m-0 border-0 p-0">
              <legend className="mb-2 font-display text-[length:var(--text-sm)] font-bold text-ink-900">
                Có hoàn học phí không?
              </legend>
              {isOwner ? (
                <RefundChoiceRadios
                  value={choice}
                  disabled={pending}
                  onChange={(next) => {
                    setChoice(next);
                    setChoiceError(null);
                    form.clearErrors("root");
                  }}
                />
              ) : (
                <HvNotice tone="info">
                  Chỉ chủ trung tâm mới hoàn học phí được. Bạn vẫn kết thúc ghi danh được, không kèm
                  khoản hoàn.
                </HvNotice>
              )}
              {choiceError ? (
                <p
                  role="alert"
                  className="mt-2 text-[length:var(--text-xs)] font-bold text-coral-600"
                >
                  {choiceError}
                </p>
              ) : null}
            </fieldset>
          ) : null}

          {refunding ? (
            <RefundSection
              previewQuery={preview}
              currentPreview={currentPreview}
              reasons={reasons.data ?? []}
              reasonsLoading={reasons.isPending}
              reasonsError={reasons.isError}
              canManageCatalog={isOwner}
              value={refund}
              onChange={(next) => {
                setRefund(next);
                setRefundErrors({});
              }}
              errors={refundErrors}
              disabled={pending}
            />
          ) : null}

          <FieldError errors={[errors.root]} />
        </FieldGroup>
      </form>
    </HvModal>
  );
}

/** The date the preview asks about, or null while the field holds no valid date. */
function previewEndedOn(endedOn: string, startedOn: string): string | null {
  if (endedOn === "") return "";
  if (!ISO_DATE.test(endedOn) || endedOn < startedOn) return null;
  return endedOn;
}

interface RefundChoiceRadiosProps {
  value: RefundChoice | null;
  disabled: boolean;
  onChange: (value: RefundChoice) => void;
}

const CHOICES: { value: RefundChoice; label: string }[] = [
  { value: "refund", label: "Có, hoàn học phí" },
  { value: "plain", label: "Không, chỉ kết thúc ghi danh" },
];

function RefundChoiceRadios({ value, disabled, onChange }: RefundChoiceRadiosProps) {
  return (
    <div className="grid gap-2 sm:grid-cols-2">
      {CHOICES.map((option) => {
        const on = value === option.value;
        return (
          <label
            key={option.value}
            className={cn(
              "flex cursor-pointer items-center gap-3 rounded-[var(--radius-md)] border-[1.5px] p-3 font-bold text-ink-900",
              on ? "border-mint-400 bg-mint-50" : "border-line-200 bg-white hover:border-mint-300",
            )}
          >
            <input
              type="radio"
              name="end-enrollment-refund"
              value={option.value}
              checked={on}
              disabled={disabled}
              onChange={() => onChange(option.value)}
              className="size-4 shrink-0 accent-mint-500"
            />
            {option.label}
          </label>
        );
      })}
    </div>
  );
}

interface RefundSectionProps {
  previewQuery: ReturnType<typeof useRefundPreview>;
  currentPreview: RefundPreview | undefined;
  reasons: Parameters<typeof RefundFields>[0]["reasons"];
  reasonsLoading: boolean;
  reasonsError: boolean;
  canManageCatalog: boolean;
  value: RefundFieldsValue;
  onChange: (next: RefundFieldsValue) => void;
  errors: RefundFieldErrors;
  disabled: boolean;
}

/** The refund fields once the preview is in, or why there is nothing to refund. */
function RefundSection({
  previewQuery,
  currentPreview,
  reasons,
  reasonsLoading,
  reasonsError,
  canManageCatalog,
  value,
  onChange,
  errors,
  disabled,
}: RefundSectionProps) {
  if (previewQuery.isError) {
    const draftInvoiceId = refundDraftInvoiceId(previewQuery.error);
    if (draftInvoiceId) return <DraftInvoiceNotice invoiceId={draftInvoiceId} />;
    return (
      <HvNotice tone="warning" title="Không hoàn được">
        {cycleErrorMessage(previewQuery.error, "Chưa tính được khoản hoàn, thử lại sau.")} Chọn
        “Không” để chỉ kết thúc ghi danh.
      </HvNotice>
    );
  }
  const shown = currentPreview ?? previewQuery.data;
  if (!shown) {
    return (
      <p role="status" className="text-[length:var(--text-sm)] text-ink-500">
        Đang tính khoản hoàn…
      </p>
    );
  }
  return (
    <div className={cn(currentPreview === undefined && "opacity-70")}>
      {reasonsError ? (
        <HvNotice tone="danger" className="mb-3">
          Không tải được danh sách lý do hoàn. Đóng hộp thoại rồi thử lại.
        </HvNotice>
      ) : null}
      <RefundFields
        idPrefix="end-enrollment-refund"
        preview={shown}
        reasons={reasons}
        reasonsLoading={reasonsLoading}
        canManageCatalog={canManageCatalog}
        value={value}
        onChange={onChange}
        errors={errors}
        disabled={disabled || currentPreview === undefined}
      />
    </div>
  );
}

/**
 * The student's cycle invoice is still a draft: nothing was collected, so
 * nothing is refunded. Deleting the draft keeps a withdrawn student from
 * being issued an invoice later; the preview then asks again.
 */
function DraftInvoiceNotice({ invoiceId }: { invoiceId: string }) {
  const discard = useDiscardInvoice(invoiceId);
  const [confirming, setConfirming] = useState(false);
  return (
    <HvNotice tone="warning" title="Phiếu của học sinh còn là nháp">
      <p>
        Phiếu chưa phát hành nên chưa thu tiền, không có gì để hoàn. Xoá phiếu nháp để học sinh đã
        nghỉ không bị phát hành phiếu sau này, rồi chọn “Không” để kết thúc ghi danh.
      </p>
      <HvButton
        type="button"
        variant="danger"
        size="sm"
        className="mt-2"
        disabled={discard.isPending}
        onClick={() => setConfirming(true)}
      >
        Xoá phiếu nháp
      </HvButton>
      <HvConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Xoá phiếu nháp?"
        description="Phiếu nháp của học sinh trong đợt này bị xoá hẳn, kể cả các khoản đã thêm."
        confirmLabel="Xoá phiếu nháp"
        tone="danger"
        pending={discard.isPending}
        onConfirm={() =>
          discard.mutate(undefined, {
            onSuccess: () => {
              setConfirming(false);
              hvToast("Đã xoá phiếu nháp.", { variant: "success" });
            },
            onError: (error) => {
              setConfirming(false);
              hvToast(invoiceErrorMessage(error, "Không xoá được phiếu nháp"), {
                variant: "danger",
              });
            },
          })
        }
      />
    </HvNotice>
  );
}
