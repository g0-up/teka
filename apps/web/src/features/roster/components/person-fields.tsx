import type { FieldError as FormFieldError, UseFormRegisterReturn } from "react-hook-form";

import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";

interface PersonField {
  registration: UseFormRegisterReturn;
  error?: FormFieldError;
}

interface PersonFieldsProps {
  /** Prefixes each input id (`<prefix>-full-name`, …) so labels stay unique per dialog. */
  idPrefix: string;
  fullName: PersonField;
  /** The contact's phone; a student never carries one. */
  phone?: PersonField;
  /** The student's disambiguating note; a contact has none. */
  displayNote?: PersonField;
}

/**
 * The person inputs a contact and a student share: full name, then the
 * contact's phone or the student's disambiguating note. Each dialog keeps its
 * own form, schema and submit; this renders only the fields.
 */
export function PersonFields({ idPrefix, fullName, phone, displayNote }: PersonFieldsProps) {
  return (
    <>
      <Field data-invalid={Boolean(fullName.error)}>
        <FieldLabel htmlFor={`${idPrefix}-full-name`}>Họ và tên</FieldLabel>
        <Input
          id={`${idPrefix}-full-name`}
          autoComplete="name"
          aria-invalid={Boolean(fullName.error)}
          {...fullName.registration}
        />
        <FieldError errors={[fullName.error]} />
      </Field>
      {phone ? (
        <Field data-invalid={Boolean(phone.error)}>
          <FieldLabel htmlFor={`${idPrefix}-phone`}>Số điện thoại</FieldLabel>
          <Input
            id={`${idPrefix}-phone`}
            type="tel"
            inputMode="numeric"
            autoComplete="tel"
            placeholder="0912345678"
            aria-invalid={Boolean(phone.error)}
            {...phone.registration}
          />
          <FieldError errors={[phone.error]} />
        </Field>
      ) : null}
      {displayNote ? (
        <Field data-invalid={Boolean(displayNote.error)}>
          <FieldLabel htmlFor={`${idPrefix}-display-note`}>Ghi chú phân biệt</FieldLabel>
          <Input
            id={`${idPrefix}-display-note`}
            aria-invalid={Boolean(displayNote.error)}
            {...displayNote.registration}
          />
          <FieldDescription>
            Dùng khi hai anh em cùng lớp trùng tên, ví dụ: An lớp 9A
          </FieldDescription>
          <FieldError errors={[displayNote.error]} />
        </Field>
      ) : null}
    </>
  );
}
