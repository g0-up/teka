import { HvButton } from "@/components/hv";

interface FormDialogFooterProps {
  /** The `id` of the `<form>` in the modal body; the submit button sits outside it. */
  formId: string;
  /** A save or delete is in flight: submit and delete lock, cancel stays available. */
  pending: boolean;
  /** Labels the submit "Lưu thay đổi" for an existing record, `createLabel` otherwise. */
  editing: boolean;
  /** Submit label when creating: a verb naming the record, e.g. "Tạo khóa học". */
  createLabel: string;
  onCancel: () => void;
  /** Shows a "Xoá" action on the far left when given. */
  onDelete?: () => void;
}

/** `HvModal` footer for a create/edit form: optional delete, cancel, and submit. */
export function FormDialogFooter({
  formId,
  pending,
  editing,
  createLabel,
  onCancel,
  onDelete,
}: FormDialogFooterProps) {
  return (
    <>
      {onDelete ? (
        <HvButton
          type="button"
          variant="ghost"
          className="mr-auto text-coral-600"
          disabled={pending}
          onClick={onDelete}
        >
          Xoá
        </HvButton>
      ) : null}
      <HvButton type="button" variant="ghost" onClick={onCancel}>
        Huỷ
      </HvButton>
      <HvButton type="submit" form={formId} disabled={pending}>
        {pending ? "Đang lưu…" : editing ? "Lưu thay đổi" : createLabel}
      </HvButton>
    </>
  );
}
