"use client";

import Link from "next/link";
import {
  useEffect,
  useState,
  useSyncExternalStore,
  type ComponentProps,
  type ReactNode,
} from "react";
import { useForm, useWatch, type UseFormRegisterReturn } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation } from "@tanstack/react-query";
import { z } from "zod";
import {
  AlertCircle,
  ArrowLeft,
  ArrowRight,
  Check,
  Eye,
  EyeOff,
  Inbox,
  KeyRound,
  LoaderCircle,
  Lock,
  Mail,
  User,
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
  eyebrow,
}: {
  title: string;
  description: string;
  eyebrow?: string;
}) {
  return (
    <div className="mb-7 space-y-2">
      {eyebrow && (
        <p className="font-mono text-[11px] font-semibold tracking-[0.14em] text-[#0e7c66] uppercase dark:text-primary">
          {eyebrow}
        </p>
      )}
      <h1 className="text-[clamp(1.85rem,3vw,2.15rem)] leading-[1.1] font-semibold tracking-[-0.04em] text-foreground">
        {title}
      </h1>
      <p className="text-[14.5px] leading-relaxed text-muted-foreground">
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
        <p
          id={`${id}-error`}
          className="flex items-center gap-1.5 text-xs font-medium text-destructive"
          role="alert"
        >
          <AlertCircle className="size-3.5 shrink-0" aria-hidden="true" />
          <span>{error}</span>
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
      <div className="relative">
        <Mail
          className="pointer-events-none absolute top-1/2 left-3.5 size-4 -translate-y-1/2 text-muted-foreground/70"
          aria-hidden="true"
        />
        <Input
          id="email"
          type="email"
          autoComplete="email"
          placeholder={text.auth.emailExample}
          className="rounded-lg pl-10"
          aria-invalid={Boolean(error)}
          aria-describedby={error ? "email-error" : undefined}
          {...field}
        />
      </div>
    </Field>
  );
}

function PasswordMeter({ value }: { value: string }) {
  const length = Array.from(value).length;
  const filled =
    length === 0 ? 0 : length < 4 ? 1 : length < 8 ? 2 : length < 10 ? 3 : 4;
  const ready = length >= 10 && length <= 128;
  const tooLong = length > 128;

  return (
    <div className="flex items-center gap-3 pt-1" aria-hidden="true">
      <div className="grid flex-1 grid-cols-4 gap-1.5">
        {[1, 2, 3, 4].map((segment) => (
          <span
            key={segment}
            className={
              segment <= filled
                ? tooLong
                  ? "h-1 rounded-full bg-destructive transition-colors duration-200"
                  : ready
                    ? "h-1 rounded-full bg-[#0e7c66] transition-colors duration-200 dark:bg-[#34d399]"
                    : "h-1 rounded-full bg-amber-500 transition-colors duration-200"
                : "h-1 rounded-full bg-muted transition-colors duration-200"
            }
          />
        ))}
      </div>
      <span
        className={
          tooLong
            ? "font-mono text-[10.5px] font-medium text-destructive tabular-nums"
            : ready
              ? "font-mono text-[10.5px] font-medium text-[#0e7c66] tabular-nums dark:text-[#34d399]"
              : "font-mono text-[10.5px] text-muted-foreground tabular-nums"
        }
      >
        {length}/10+
      </span>
    </div>
  );
}

function PasswordField({
  field,
  error,
  newPassword = false,
  forgot = false,
  watchedValue = "",
}: {
  field: UseFormRegisterReturn;
  error?: string;
  newPassword?: boolean;
  forgot?: boolean;
  watchedValue?: string;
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
            className="text-[12.5px] font-semibold text-[#0e7c66] transition-colors hover:underline dark:text-primary"
          >
            {text.auth.forgot}
          </Link>
        )
      }
    >
      <div className="relative">
        <Lock
          className="pointer-events-none absolute top-1/2 left-3.5 size-4 -translate-y-1/2 text-muted-foreground/70"
          aria-hidden="true"
        />
        <Input
          id="password"
          type={visible ? "text" : "password"}
          autoComplete={newPassword ? "new-password" : "current-password"}
          className="rounded-lg pr-11 pl-10"
          aria-invalid={Boolean(error)}
          aria-describedby={
            error ? "password-error" : newPassword ? "password-hint" : undefined
          }
          {...field}
        />
        <button
          type="button"
          className="absolute inset-y-0 right-0 grid w-11 place-items-center rounded-r-lg text-muted-foreground transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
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
        <div className="space-y-1">
          <PasswordMeter value={watchedValue} />
          <p id="password-hint" className="text-xs text-muted-foreground">
            {text.auth.passwordHint}
          </p>
        </div>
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
      <div className="relative">
        <KeyRound
          className="pointer-events-none absolute top-1/2 left-3.5 size-4 -translate-y-1/2 text-muted-foreground/70"
          aria-hidden="true"
        />
        <Input
          id="token"
          autoComplete="one-time-code"
          autoCapitalize="none"
          spellCheck={false}
          className="rounded-lg pl-10 font-mono text-[13px]"
          aria-invalid={Boolean(error)}
          aria-describedby={error ? "token-error" : undefined}
          {...field}
        />
      </div>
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
      className="mt-1 h-11 w-full justify-center rounded-lg bg-[#0b1220] text-white shadow-sm transition-colors hover:bg-[#1a2538] dark:bg-primary dark:text-primary-foreground dark:hover:bg-primary/90"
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
    <p className="mt-7 border-t border-border/80 pt-5 text-center text-sm text-muted-foreground">
      {signup ? text.auth.existingAccount : text.auth.newAccount}{" "}
      <Link
        className="font-semibold text-[#0e7c66] transition-colors hover:underline dark:text-primary"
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
      className="mt-6 inline-flex w-fit items-center gap-2 text-sm font-semibold text-[#0e7c66] transition-colors hover:underline dark:text-primary"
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
      <div className="mb-5 grid size-12 place-items-center rounded-xl border border-[#0e7c66]/20 bg-accent text-[#0e7c66] dark:border-primary/25 dark:text-primary">
        <Icon className="size-[22px]" aria-hidden="true" />
      </div>
      <FormHeading
        eyebrow={success ? "All set" : "Next step"}
        title={title}
        description={description}
      />
      <Button
        asChild
        className="w-full rounded-lg bg-[#0b1220] text-white hover:bg-[#1a2538] dark:bg-primary dark:text-primary-foreground dark:hover:bg-primary/90"
      >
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
        eyebrow="Workspace access"
        title={text.auth.login}
        description={text.auth.loginDescription}
      />
      {connectionNotice && (
        <p
          role="alert"
          className="mb-5 flex items-start gap-2 rounded-lg border border-warning-foreground/15 bg-warning p-3 text-sm text-warning-foreground"
        >
          <AlertCircle className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          <span>{text.errors.connection_unavailable}</span>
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
            className="mt-4 block text-sm font-semibold text-[#0e7c66] hover:underline dark:text-primary"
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
  const passwordValue = useWatch({
    control: form.control,
    name: "password",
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
        eyebrow="Get started"
        title={text.auth.signup}
        description={text.auth.signupDescription}
      />
      <AuthForm onSubmit={form.handleSubmit((value) => mutation.mutate(value))}>
        <Field id="name" label={text.auth.name} error={error}>
          <div className="relative">
            <User
              className="pointer-events-none absolute top-1/2 left-3.5 size-4 -translate-y-1/2 text-muted-foreground/70"
              aria-hidden="true"
            />
            <Input
              id="name"
              autoComplete="name"
              className="rounded-lg pl-10"
              aria-invalid={Boolean(error)}
              aria-describedby={error ? "name-error" : undefined}
              {...form.register("name")}
            />
          </div>
        </Field>
        <EmailField
          field={form.register("email")}
          error={form.formState.errors.email?.message}
        />
        <PasswordField
          field={form.register("password")}
          error={form.formState.errors.password?.message}
          newPassword
          watchedValue={passwordValue}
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
        eyebrow="Verification"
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
        eyebrow="Account recovery"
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
  const passwordValue = useWatch({
    control: form.control,
    name: "password",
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
        eyebrow="Account recovery"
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
          watchedValue={passwordValue}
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
