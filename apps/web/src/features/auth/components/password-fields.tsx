import type { FieldError as FormFieldError, UseFormRegisterReturn } from "react-hook-form";

import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";

interface PasswordInput {
  registration: UseFormRegisterReturn;
  error?: FormFieldError;
}

interface PasswordFieldsProps {
  passwordLabel: string;
  password: PasswordInput;
  confirmPassword: PasswordInput;
}

/**
 * New-password + confirmation inputs. Presentation only: each page keeps its
 * own schema, submit handler and error mapping.
 */
export function PasswordFields({ passwordLabel, password, confirmPassword }: PasswordFieldsProps) {
  return (
    <>
      <Field data-invalid={Boolean(password.error)}>
        <FieldLabel htmlFor="password">{passwordLabel}</FieldLabel>
        <Input
          id="password"
          type="password"
          autoComplete="new-password"
          aria-invalid={Boolean(password.error)}
          {...password.registration}
        />
        <FieldError errors={[password.error]} />
      </Field>
      <Field data-invalid={Boolean(confirmPassword.error)}>
        <FieldLabel htmlFor="confirm_password">Xác nhận mật khẩu</FieldLabel>
        <Input
          id="confirm_password"
          type="password"
          autoComplete="new-password"
          aria-invalid={Boolean(confirmPassword.error)}
          {...confirmPassword.registration}
        />
        <FieldError errors={[confirmPassword.error]} />
      </Field>
    </>
  );
}
