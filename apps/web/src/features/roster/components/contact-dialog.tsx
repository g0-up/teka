import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect } from "react";
import { useForm } from "react-hook-form";

import { HvButton, HvModal } from "@/components/hv";
import { FieldError, FieldGroup } from "@/components/ui/field";
import { useApiFormErrors } from "@/lib/forms/use-api-form-errors";

import { useCreateContact, useUpdateContact } from "../hooks/use-contacts";
import { contactInputSchema, type Contact, type ContactInput } from "../schemas/roster-schemas";
import { PersonFields } from "./person-fields";

export interface ContactDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Present in edit mode; absent when creating a new contact. */
  contact?: Contact;
  /** Fires with the created/updated contact after a successful submit. */
  onSuccess?: (contact: Contact) => void;
}

const emptyValues: ContactInput = { full_name: "", phone: "" };

/**
 * Create/edit for a contact — the phone-owning parent/guardian record every
 * student must reference (PRD R1: phone lives on the contact, never on the
 * student).
 */
export function ContactDialog({ open, onOpenChange, contact, onSuccess }: ContactDialogProps) {
  const isEdit = Boolean(contact);
  const form = useForm<ContactInput>({
    resolver: zodResolver(contactInputSchema),
    defaultValues: contact
      ? { full_name: contact.full_name, phone: contact.phone ?? "" }
      : emptyValues,
  });
  const createMutation = useCreateContact();
  const updateMutation = useUpdateContact(contact?.id ?? "");
  const mutation = isEdit ? updateMutation : createMutation;
  // A duplicate phone comes back as CONFLICT with no fields map.
  const handleApiError = useApiFormErrors(form, { conflictField: "phone" });

  useEffect(() => {
    if (open) {
      form.reset(
        contact ? { full_name: contact.full_name, phone: contact.phone ?? "" } : emptyValues,
      );
    }
    // form is stable from react-hook-form and not a meaningful dependency here.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, contact]);

  const onSubmit = form.handleSubmit((values) => {
    mutation.mutate(values, {
      onSuccess: (result) => {
        onOpenChange(false);
        onSuccess?.(result);
      },
      onError: handleApiError,
    });
  });

  const { errors } = form.formState;

  return (
    <HvModal
      open={open}
      onOpenChange={onOpenChange}
      title={isEdit ? "Sửa người liên hệ" : "Thêm người liên hệ"}
      footer={
        <>
          <HvButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            Huỷ
          </HvButton>
          <HvButton type="submit" form="contact-dialog-form" disabled={mutation.isPending}>
            {mutation.isPending ? "Đang lưu…" : isEdit ? "Lưu thay đổi" : "Lưu"}
          </HvButton>
        </>
      }
    >
      <form id="contact-dialog-form" onSubmit={(event) => void onSubmit(event)} noValidate>
        <FieldGroup>
          <PersonFields
            idPrefix="contact"
            fullName={{ registration: form.register("full_name"), error: errors.full_name }}
            phone={{ registration: form.register("phone"), error: errors.phone }}
          />
          <FieldError errors={[errors.root]} />
        </FieldGroup>
      </form>
    </HvModal>
  );
}
