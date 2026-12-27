import { useState } from "react";

import { useForm } from "@tanstack/react-form";

import { Eye, EyeOff, Lock, Mail, User as UserIcon } from "lucide-react";
import { z } from "zod";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { MARKETING_CONSENT_NOTICE } from "@/models";

const signUpSchema = z
  .object({
    name: z.string().nonempty("Name is required"),
    email: z.email("Please enter a valid email address"),
    password: z
      .string()
      .min(8, "Password must be at least 8 characters")
      .regex(
        /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)/,
        "Password must contain at least one uppercase letter, one lowercase letter, and one number",
      ),
    confirmPassword: z.string(),
    marketingConsent: z.boolean(),
  })
  .refine((data) => data.password === data.confirmPassword, {
    message: "Passwords don't match",
    path: ["confirmPassword"],
  });

export type SignUpFormValues = z.infer<typeof signUpSchema>;

type SignUpFormProps = {
  onSubmit: (values: SignUpFormValues) => Promise<void>;
  onError: (error: unknown) => void;
};

export function SignUpForm({ onSubmit, onError }: SignUpFormProps) {
  const [showPassword, setShowPassword] = useState<boolean>(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState<boolean>(false);

  const form = useForm({
    defaultValues: {
      name: "",
      email: "",
      password: "",
      confirmPassword: "",
      marketingConsent: false,
    } as SignUpFormValues,
    validators: {
      onMount: signUpSchema,
      onChange: signUpSchema,
    },
    onSubmit: async ({ value }) => {
      try {
        await onSubmit(value);
      } catch (error) {
        onError(error);
      }
    },
  });

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        e.stopPropagation();
        form.handleSubmit();
      }}
    >
      <div className="flex flex-col gap-2">
        <form.Field name="name">
          {(field) => (
            <Field data-invalid={field.state.meta.isTouched && field.state.meta.errors.length > 0}>
              <FieldLabel htmlFor={field.name}>Full Name</FieldLabel>
              <div className="relative">
                <UserIcon className="absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                  id={field.name}
                  value={field.state.value}
                  aria-invalid={field.state.meta.isTouched && field.state.meta.errors.length > 0}
                  className="pl-10"
                  onChange={(e) => field.handleChange(e.target.value)}
                  onBlur={field.handleBlur}
                />
              </div>
              <FieldError errors={field.state.meta.isTouched ? field.state.meta.errors : []} />
            </Field>
          )}
        </form.Field>

        <form.Field name="email">
          {(field) => (
            <Field data-invalid={field.state.meta.isTouched && field.state.meta.errors.length > 0}>
              <FieldLabel htmlFor={field.name}>Email</FieldLabel>
              <div className="relative">
                <Mail className="absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                  id={field.name}
                  type="email"
                  aria-invalid={field.state.meta.isTouched && field.state.meta.errors.length > 0}
                  value={field.state.value}
                  className="pl-10"
                  onChange={(e) => field.handleChange(e.target.value)}
                  onBlur={field.handleBlur}
                />
              </div>
              <FieldError errors={field.state.meta.isTouched ? field.state.meta.errors : []} />
            </Field>
          )}
        </form.Field>

        <form.Field name="password">
          {(field) => (
            <Field data-invalid={field.state.meta.isTouched && field.state.meta.errors.length > 0}>
              <FieldLabel htmlFor={field.name}>Password</FieldLabel>
              <div className="relative">
                <Lock className="absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                  id={field.name}
                  type={showPassword ? "text" : "password"}
                  aria-invalid={field.state.meta.isTouched && field.state.meta.errors.length > 0}
                  value={field.state.value}
                  className="pr-10 pl-10"
                  onChange={(e) => field.handleChange(e.target.value)}
                  onBlur={field.handleBlur}
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((p) => !p)}
                  className="absolute top-1/2 right-3 -translate-y-1/2"
                  aria-label={showPassword ? "Hide password" : "Show password"}
                  aria-pressed={showPassword}
                >
                  {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                </button>
              </div>
              <FieldError errors={field.state.meta.isTouched ? field.state.meta.errors : []} />
            </Field>
          )}
        </form.Field>

        <form.Field name="confirmPassword">
          {(field) => (
            <Field data-invalid={field.state.meta.isTouched && field.state.meta.errors.length > 0}>
              <FieldLabel htmlFor={field.name}>Confirm Password</FieldLabel>
              <div className="relative">
                <Lock className="absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                  id={field.name}
                  type={showConfirmPassword ? "text" : "password"}
                  aria-invalid={field.state.meta.isTouched && field.state.meta.errors.length > 0}
                  value={field.state.value}
                  className="pr-10 pl-10"
                  onChange={(e) => field.handleChange(e.target.value)}
                  onBlur={field.handleBlur}
                />
                <button
                  type="button"
                  onClick={() => setShowConfirmPassword((p) => !p)}
                  className="absolute top-1/2 right-3 -translate-y-1/2"
                  aria-label={
                    showConfirmPassword ? "Hide confirm password" : "Show confirm password"
                  }
                  aria-pressed={showConfirmPassword}
                >
                  {showConfirmPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                </button>
              </div>
              <FieldError errors={field.state.meta.isTouched ? field.state.meta.errors : []} />
            </Field>
          )}
        </form.Field>

        <form.Field name="marketingConsent">
          {(field) => (
            <div className="flex items-start gap-2">
              <Checkbox
                id={field.name}
                checked={field.state.value}
                onCheckedChange={(checked) => field.handleChange(checked === true)}
                className="mt-0.5"
              />
              <FieldLabel
                htmlFor={field.name}
                className="cursor-pointer text-sm leading-snug font-normal"
              >
                {MARKETING_CONSENT_NOTICE}
              </FieldLabel>
            </div>
          )}
        </form.Field>

        <form.Subscribe selector={(state) => [state.canSubmit, state.isSubmitting]}>
          {([canSubmit, isSubmitting]) => (
            <Button type="submit" className="mt-4 w-full" disabled={!canSubmit}>
              {isSubmitting ? "Registering..." : "Sign Up"}
            </Button>
          )}
        </form.Subscribe>
      </div>
    </form>
  );
}
