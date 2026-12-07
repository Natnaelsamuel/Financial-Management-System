"use client";

import Link from "next/link";
import {
  useEffect,
  useState,
  useSyncExternalStore,
  type ComponentProps,
  type ReactNode,
} from "react";
import { useForm, type UseFormRegisterReturn } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation } from "@tanstack/react-query";
import { z } from "zod";
import {
  ArrowLeft,
  ArrowRight,
  Check,
  Eye,
  EyeOff,
  Inbox,
  LoaderCircle,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input, Label } from "@/components/ui/input";
import { Loading } from "@/components/chrome";
import { api, ApiError, restoreSession } from "@/lib/api";
import { text } from "@/lib/i18n";
import { routes } from "@/lib/routes";
import { announceSessionChange } from "@/lib/session-events";

const email = z
  .string()
  .trim()
  .email(text.validation.email)
  .max(254, text.validation.email);
const password = z.string().refine((value) => {
  const length = Array.from(value).length;
  return length >= 10 && length <= 128;
}, text.validation.passwordLength);
const token = z
  .string()
  .trim()
  .regex(/^[A-Za-z0-9_-]{43}$/, text.validation.token);
const loginSchema = z.object({
  email,
  password: z
    .string()
    .min(1, text.validation.password)
    .max(128, text.validation.passwordLength),
});
const signupSchema = z.object({
  email,
  password,
  name: z
    .string()
    .trim()
    .min(1, text.validation.name)
    .max(120, text.validation.name),
});
const forgotSchema = z.object({ email });
const verifySchema = z.object({ token });
const resetSchema = z.object({ token, password });

const subscribeToHydration = () => () => {};

function AuthForm({ onSubmit, children }: ComponentProps<"form">) {
  const ready = useSyncExternalStore(
    subscribeToHydration,
    () => true,
    () => false,
  );
  return (
    <form method="post" onSubmit={onSubmit} noValidate>
      <fieldset className="min-w-0 space-y-5" disabled={!ready}>
        {children}
      </fieldset>
    </form>
  );
}

export function FormHeading({
  title,
  description,
}: {
  title: string;
  description: string;
}) {
  return (
    <div className="mb-[30px] space-y-2.5">
      <h1 className="text-[clamp(2rem,4vw,2.75rem)] leading-[1.08] font-semibold tracking-[-0.055em]">
        {title}
      </h1>
      <p className="max-w-md text-[15px] leading-relaxed text-muted-foreground">
        {description}
      </p>
    </div>
  );
}

function Field({
  id,
  label,
  error,
  action,
  children,
}: {
  id: string;
  label: string;
  error?: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="space-y-2">
      <div className="flex min-h-5 items-center justify-between gap-3">
        <Label htmlFor={id}>{label}</Label>
        {action}
      </div>
      {children}
      {error && (
        <p id={`${id}-error`} className="text-xs text-destructive" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

function EmailField({
  field,
  error,
}: {
  field: UseFormRegisterReturn;
  error?: string;
}) {
  return (
    <Field id="email" label={text.auth.email} error={error}>
      <Input
        id="email"
        type="email"
        autoComplete="email"
        placeholder={text.auth.emailExample}
        aria-invalid={Boolean(error)}
        aria-describedby={error ? "email-error" : undefined}
        {...field}
      />
    </Field>
  );
}

function PasswordField({
  field,
  error,
  newPassword = false,
  forgot = false,
}: {
  field: UseFormRegisterReturn;
  error?: string;
  newPassword?: boolean;
  forgot?: boolean;
}) {
  const [visible, setVisible] = useState(false);
  return (
    <Field
      id="password"
      label={newPassword ? text.auth.newPassword : text.auth.password}
      error={error}
      action={
        forgot && (
          <Link
            href={routes.forgot}
            className="text-[13px] font-semibold text-primary hover:underline"
          >
            {text.auth.forgot}
          </Link>
        )
      }
    >
      <div className="relative">
        <Input
          id="password"
          type={visible ? "text" : "password"}
          autoComplete={newPassword ? "new-password" : "current-password"}
          className="pr-11"
          aria-invalid={Boolean(error)}
          aria-describedby={
            error ? "password-error" : newPassword ? "password-hint" : undefined
          }
          {...field}
        />
        <button
          type="button"
          className="absolute inset-y-0 right-0 grid w-11 place-items-center rounded-r-md text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
          aria-label={visible ? text.auth.hidePassword : text.auth.showPassword}
          onClick={() => setVisible(!visible)}
        >
          {visible ? (
            <EyeOff aria-hidden="true" className="size-4" />
          ) : (
            <Eye aria-hidden="true" className="size-4" />
          )}
        </button>
      </div>
      {newPassword && (
        <p id="password-hint" className="text-xs text-muted-foreground">
          {text.auth.passwordHint}
        </p>
      )}
    </Field>
  );
}

function TokenField({
  field,
  error,
  label,
}: {
  field: UseFormRegisterReturn;
  error?: string;
  label: string;
}) {
  return (
    <Field id="token" label={label} error={error}>
      <Input
        id="token"
        autoComplete="one-time-code"
        autoCapitalize="none"
        spellCheck={false}
        aria-invalid={Boolean(error)}
        aria-describedby={error ? "token-error" : undefined}
        {...field}
      />
    </Field>
  );
}

function Submit({
  pending,
  children,
}: {
  pending: boolean;
  children: ReactNode;
}) {
  return (
    <Button
      type="submit"
      className="h-11 w-full justify-center"
      disabled={pending}
      aria-busy={pending}
    >
      {children}
      {pending ? (
        <LoaderCircle className="animate-spin" aria-hidden="true" />
      ) : (
        <ArrowRight aria-hidden="true" />
      )}
    </Button>
  );
}

function AuthFooter({ signup = false }: { signup?: boolean }) {
  return (
    <p className="mt-8 border-t border-border pt-6 text-center text-sm text-muted-foreground">
      {signup ? text.auth.existingAccount : text.auth.newAccount}{" "}
      <Link
        className="font-semibold text-primary hover:underline"
        href={signup ? routes.login : routes.signup}
      >
        {signup ? text.auth.login : text.auth.signup}
      </Link>
    </p>
  );
}

function BackToLogin() {
  return (
    <Link
      href={routes.login}
      className="mt-7 inline-flex w-fit items-center gap-2 text-sm font-semibold text-primary hover:underline"
    >
      <ArrowLeft className="size-4" aria-hidden="true" />
      {text.auth.back}
    </Link>
  );
}

function Confirmation({
  title,
  description,
  next,
  label,
  success = false,
}: {
  title: string;
  description: string;
  next: string;
  label: string;
  success?: boolean;
}) {
  const Icon = success ? Check : Inbox;
  return (
    <div>
      <div className="mb-6 grid size-12 place-items-center rounded-xl bg-accent text-accent-foreground">
        <Icon className="size-[22px]" aria-hidden="true" />
      </div>
      <FormHeading title={title} description={description} />
      <Button asChild className="w-full">
        <Link href={next}>
          {label}
          <ArrowRight aria-hidden="true" />
        </Link>
      </Button>
      {next !== routes.login && <BackToLogin />}
    </div>
  );
}

export function LoginForm({
  next,
  connectionNotice,
}: {
  next: string;
  connectionNotice: boolean;
}) {
  const form = useForm<z.infer<typeof loginSchema>>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: "", password: "" },
  });
  const mutation = useMutation({
    mutationFn: api.login,
    onSuccess: () => {
      announceSessionChange();
      window.location.replace(next);
    },
  });
  return (
    <>
      <FormHeading
        title={text.auth.login}
        description={text.auth.loginDescription}
      />
      {connectionNotice && (
        <p
          role="alert"
          className="mb-5 rounded-md bg-warning p-3 text-sm text-warning-foreground"
        >
          {text.errors.connection_unavailable}
        </p>
      )}
      <AuthForm onSubmit={form.handleSubmit((value) => mutation.mutate(value))}>
        <EmailField
          field={form.register("email")}
          error={form.formState.errors.email?.message}
        />
        <PasswordField
          field={form.register("password")}
          error={form.formState.errors.password?.message}
          forgot
        />
        <Submit pending={mutation.isPending || mutation.isSuccess}>
          {text.auth.login}
        </Submit>
      </AuthForm>
      {mutation.error instanceof ApiError &&
        mutation.error.code === "email_not_verified" && (
          <Link
            href={routes.verify}
            className="mt-4 block text-sm font-semibold text-primary hover:underline"
          >
            {text.auth.haveCode}
          </Link>
        )}
      <AuthFooter />
    </>
  );
}

export function SignupForm() {
  const form = useForm<z.infer<typeof signupSchema>>({
    resolver: zodResolver(signupSchema),
    defaultValues: { name: "", email: "", password: "" },
  });
  const mutation = useMutation({ mutationFn: api.signup });
  if (mutation.isSuccess)
    return (
      <Confirmation
        title={text.auth.checkEmail}
        description={text.auth.signupSent}
        next={routes.verify}
        label={text.auth.haveCode}
      />
    );
  const error = form.formState.errors.name?.message;
  return (
    <>
      <FormHeading
        title={text.auth.signup}
        description={text.auth.signupDescription}
      />
      <AuthForm onSubmit={form.handleSubmit((value) => mutation.mutate(value))}>
        <Field id="name" label={text.auth.name} error={error}>
          <Input
            id="name"
            autoComplete="name"
            aria-invalid={Boolean(error)}
            aria-describedby={error ? "name-error" : undefined}
            {...form.register("name")}
          />
        </Field>
        <EmailField
          field={form.register("email")}
          error={form.formState.errors.email?.message}
        />
        <PasswordField
          field={form.register("password")}
          error={form.formState.errors.password?.message}
          newPassword
        />
        <Submit pending={mutation.isPending}>{text.auth.signup}</Submit>
      </AuthForm>
      <AuthFooter signup />
    </>
  );
}

function useEmailToken(setToken: (value: string) => void) {
  useEffect(() => {
    const incoming = new URLSearchParams(window.location.hash.slice(1)).get(
      "token",
    );
    if (incoming) {
      setToken(incoming);
      window.history.replaceState(
        window.history.state,
        "",
        window.location.pathname + window.location.search,
      );
    }
  }, [setToken]);
}

export function VerifyForm() {
  const form = useForm<z.infer<typeof verifySchema>>({
    resolver: zodResolver(verifySchema),
    defaultValues: { token: "" },
  });
  useEmailToken((value) => form.setValue("token", value));
  const mutation = useMutation({ mutationFn: api.verify });
  if (mutation.isSuccess)
    return (
      <Confirmation
        title={text.auth.verified}
        description={text.auth.verifiedDescription}
        next={routes.login}
        label={text.auth.login}
        success
      />
    );
  return (
    <>
      <FormHeading
        title={text.auth.verify}
        description={text.auth.verifyDescription}
      />
      <AuthForm
        onSubmit={form.handleSubmit(({ token }) => mutation.mutate(token))}
      >
        <TokenField
          field={form.register("token")}
          error={form.formState.errors.token?.message}
          label={text.auth.verifyCode}
        />
        <Submit pending={mutation.isPending}>{text.auth.verifyButton}</Submit>
      </AuthForm>
      <BackToLogin />
    </>
  );
}

export function ForgotForm() {
  const form = useForm<z.infer<typeof forgotSchema>>({
    resolver: zodResolver(forgotSchema),
    defaultValues: { email: "" },
  });
  const mutation = useMutation({ mutationFn: api.forgot });
  if (mutation.isSuccess)
    return (
      <Confirmation
        title={text.auth.checkEmail}
        description={text.auth.resetSent}
        next={routes.reset}
        label={text.auth.enterResetCode}
      />
    );
  return (
    <>
      <FormHeading
        title={text.auth.forgotTitle}
        description={text.auth.forgotDescription}
      />
      <AuthForm
        onSubmit={form.handleSubmit(({ email }) => mutation.mutate(email))}
      >
        <EmailField
          field={form.register("email")}
          error={form.formState.errors.email?.message}
        />
        <Submit pending={mutation.isPending}>{text.auth.sendReset}</Submit>
      </AuthForm>
      <BackToLogin />
    </>
  );
}

export function ResetForm() {
  const form = useForm<z.infer<typeof resetSchema>>({
    resolver: zodResolver(resetSchema),
    defaultValues: { token: "", password: "" },
  });
  useEmailToken((value) => form.setValue("token", value));
  const mutation = useMutation({
    mutationFn: api.reset,
    onSuccess: announceSessionChange,
  });
  if (mutation.isSuccess)
    return (
      <Confirmation
        title={text.auth.resetComplete}
        description={text.auth.resetCompleteDescription}
        next={routes.login}
        label={text.auth.login}
        success
      />
    );
  return (
    <>
      <FormHeading
        title={text.auth.reset}
        description={text.auth.resetDescription}
      />
      <AuthForm onSubmit={form.handleSubmit((value) => mutation.mutate(value))}>
        <TokenField
          field={form.register("token")}
          error={form.formState.errors.token?.message}
          label={text.auth.resetCode}
        />
        <PasswordField
          field={form.register("password")}
          error={form.formState.errors.password?.message}
          newPassword
        />
        <Submit pending={mutation.isPending}>{text.auth.resetButton}</Submit>
      </AuthForm>
      <BackToLogin />
    </>
  );
}

export function SessionRefresh({ next }: { next: string }) {
  useEffect(() => {
    let active = true;
    restoreSession().then(
      () => {
        if (active) window.location.replace(next);
      },
      (error: unknown) => {
        if (!active) return;
        const params = new URLSearchParams({ next });
        if (
          error instanceof ApiError &&
          (error.status === 0 || error.status >= 500)
        )
          params.set("notice", "connection");
        window.location.replace(`${routes.login}?${params}`);
      },
    );
    return () => {
      active = false;
    };
  }, [next]);
  return <Loading label={text.auth.restoring} />;
}
