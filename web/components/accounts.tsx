"use client";

import Link from "next/link";
import { useId, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm, useWatch } from "react-hook-form";
import { z } from "zod";
import {
  ChevronRight,
  Download,
  FileSpreadsheet,
  Layers3,
  Plus,
} from "lucide-react";
import { Loading } from "@/components/chrome";
import {
  ImportDialog,
  TemplatePicker,
  useRefreshChart,
} from "@/components/chart-sources";
import {
  Confirm,
  ErrorNotice,
  Field,
  Modal,
  Pagination,
  Select,
  Table,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading, StatusBadge } from "@/components/workspace-pages";
import {
  api,
  ApiError,
  type Account,
  type AccountInput,
  type AccountNode,
} from "@/lib/api";
import { expandAccount, text } from "@/lib/i18n";
import { accountLedgerPath } from "@/lib/routes";
import { downloadFile } from "@/lib/utils";

const copy = text.features;
const label = text.directory;
const types = ["asset", "liability", "equity", "revenue", "expense"] as const;
const schema = z.object({
  code: z.string().regex(/^[A-Za-z0-9]{1,20}$/, copy.accountCodeValidation),
  name: z
    .string()
    .trim()
    .min(1, copy.accountNameValidation)
    .max(200, copy.accountNameValidation),
  type: z.enum(types),
  subtype: z
    .string()
    .trim()
    .refine(
      (value) => value === "" || /^[a-z][a-z0-9_]{0,63}$/.test(value),
      copy.accountSubtypeValidation,
    ),
  parent_id: z.string(),
  is_postable: z.boolean(),
});
type AccountForm = z.infer<typeof schema>;

function AccountEditor({
  account,
  close,
}: {
  account?: Account;
  close: () => void;
}) {
  const refresh = useRefreshChart();
  const { company } = useWorkspace();
  const formId = useId();
  const form = useForm<AccountForm>({
    resolver: zodResolver(schema),
    defaultValues: {
      code: account?.code ?? "",
      name: account?.name ?? "",
      type: account?.type ?? "asset",
      subtype: account?.subtype ?? "",
      parent_id: account?.parent_id ?? "",
      is_postable: account?.is_postable ?? true,
    },
  });
  const accountType = useWatch({ control: form.control, name: "type" });
  const parentId = useWatch({ control: form.control, name: "parent_id" });
  const candidates = useQuery({
    queryKey: ["tenant", company?.id, "accounts", "parents"],
    queryFn: ({ signal }) => api.allAccounts(signal),
  });
  const save = useMutation({
    mutationFn: (values: AccountForm) => {
      const body: AccountInput = {
        ...values,
        subtype: values.subtype || null,
        parent_id: values.parent_id || null,
      };
      return account
        ? api.updateAccount(account.id, body)
        : api.createAccount(body);
    },
    meta: { inlineError: true },
    onSuccess: async () => {
      await refresh();
      close();
    },
    onError: (error) => {
      if (!(error instanceof ApiError)) return;
      for (const { field, message } of error.details) {
        if (field && field in schema.shape && message)
          form.setError(
            field as keyof AccountForm,
            { type: "server", message },
            { shouldFocus: true },
          );
      }
    },
  });
  const errors = form.formState.errors;
  const id = (name: string) => `${formId}-${name}`;
  const controls = (name: keyof AccountForm) => ({
    id: id(name),
    "aria-invalid": !!errors[name],
    "aria-describedby": errors[name] ? `${id(name)}-error` : undefined,
  });
  const parents = (candidates.data ?? []).filter(
    (item) =>
      !item.is_postable && item.type === accountType && item.id !== account?.id,
  );
  const typeField = form.register("type");
  return (
    <Modal
      title={account ? copy.accountEdit : copy.accountAdd}
      close={close}
      busy={save.isPending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit((values) => save.mutate(values))}
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            id={id("code")}
            label={copy.accountCode}
            error={errors.code?.message}
          >
            <Input {...controls("code")} {...form.register("code")} />
          </Field>
          <Field
            id={id("name")}
            label={copy.accountName}
            error={errors.name?.message}
          >
            <Input {...controls("name")} {...form.register("name")} />
          </Field>
          <Field
            id={id("type")}
            label={copy.accountType}
            error={errors.type?.message}
          >
            <Select
              {...controls("type")}
              {...typeField}
              onChange={(event) => {
                void typeField.onChange(event);
                form.setValue("parent_id", "");
              }}
            >
              {types
                .filter((kind) => !account?.is_system || account.type === kind)
                .map((kind) => (
                  <option value={kind} key={kind}>
                    {text.accountTypes[kind]}
                  </option>
                ))}
            </Select>
          </Field>
          <Field
            id={id("subtype")}
            label={copy.accountSubtype}
            error={errors.subtype?.message}
          >
            <Input {...controls("subtype")} {...form.register("subtype")} />
          </Field>
        </div>
        <Field
          id={id("parent_id")}
          label={copy.accountParent}
          error={errors.parent_id?.message}
        >
          <Select
            {...controls("parent_id")}
            {...form.register("parent_id")}
            value={parentId}
            disabled={candidates.isPending}
          >
            <option value="">{copy.accountNoParent}</option>
            {parents.map((parent) => (
              <option key={parent.id} value={parent.id}>
                {parent.code} · {parent.name}
              </option>
            ))}
          </Select>
        </Field>
        <label className="flex items-center gap-2 text-sm font-semibold">
          <input
            type="checkbox"
            className="size-4 accent-primary"
            {...controls("is_postable")}
            {...form.register("is_postable")}
          />
          {copy.accountPostable}
        </label>
        {errors.is_postable && (
          <p
            id={`${id("is_postable")}-error`}
            role="alert"
            className="text-xs text-destructive"
          >
            {errors.is_postable.message}
          </p>
        )}
        <ErrorNotice
          error={
            save.error instanceof ApiError &&
            save.error.details.some(
              ({ field }) => field && field in schema.shape,
            )
              ? null
              : (save.error ?? candidates.error)
          }
        />
        <div className="flex justify-end gap-2 pt-1">
          <Button variant="outline" disabled={save.isPending} onClick={close}>
            {copy.cancel}
          </Button>
          <Button
            type="submit"
            disabled={save.isPending || !candidates.isSuccess}
          >
            {account ? copy.save : copy.accountAdd}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

type AccountAction =
  | {
      kind: "edit" | "deactivate" | "reactivate" | "delete";
      account: AccountNode;
    }
  | { kind: "add" | "import" | "templates" };

function ChartRows({
  nodes,
  level = 0,
  admin,
  openAction,
}: {
  nodes: AccountNode[];
  level?: number;
  admin: boolean;
  openAction: (action: AccountAction) => void;
}) {
  return nodes.map((node) => (
    <ChartRow
      key={node.id}
      node={node}
      level={level}
      admin={admin}
      openAction={openAction}
    />
  ));
}

function ChartRow({
  node,
  level,
  admin,
  openAction,
}: {
  node: AccountNode;
  level: number;
  admin: boolean;
  openAction: (action: AccountAction) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  return (
    <>
      <tr className="hover:bg-muted/40">
        <td className="min-w-52">
          <div
            className="flex items-center gap-1.5"
            style={{ paddingInlineStart: level * 18 }}
          >
            {node.children.length ? (
              <Button
                variant="ghost"
                size="icon"
                className="size-7"
                aria-expanded={expanded}
                aria-label={expandAccount(node.name, expanded)}
                onClick={() => setExpanded(!expanded)}
              >
                <ChevronRight
                  className={expanded ? "rotate-90" : undefined}
                  aria-hidden="true"
                />
              </Button>
            ) : (
              <span className="size-7 shrink-0" aria-hidden="true" />
            )}
            <div className="min-w-0">
              <span className="mr-2 font-mono text-xs text-muted-foreground">
                {node.code}
              </span>
              <span className="font-semibold">{node.name}</span>
            </div>
          </div>
        </td>
        <td>{text.accountTypes[node.type]}</td>
        <td className="text-muted-foreground">
          {node.is_postable ? copy.accountPostableLabel : copy.accountHeader}
        </td>
        <td className="text-muted-foreground">
          {text.balances[node.normal_balance]}
        </td>
        <td>
          <StatusBadge status={node.is_active ? "active" : "inactive"} />
        </td>
        <td>
          <div className="flex flex-wrap gap-1">
            <Button asChild size="sm" variant="ghost">
              <Link href={accountLedgerPath(node.id)}>View ledger</Link>
            </Button>
            {admin && (
              <>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => openAction({ kind: "edit", account: node })}
                >
                  {copy.accountEdit}
                </Button>
                {!node.is_system && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() =>
                      openAction({
                        kind: node.is_active ? "deactivate" : "reactivate",
                        account: node,
                      })
                    }
                  >
                    {node.is_active
                      ? copy.accountDeactivate
                      : copy.accountReactivate}
                  </Button>
                )}
                {!node.is_system && !node.children.length && (
                  <Button
                    size="sm"
                    variant="ghost"
                    className="text-destructive"
                    onClick={() =>
                      openAction({ kind: "delete", account: node })
                    }
                  >
                    {copy.accountDelete}
                  </Button>
                )}
              </>
            )}
          </div>
        </td>
      </tr>
      {expanded && (
        <ChartRows
          nodes={node.children}
          level={level + 1}
          admin={admin}
          openAction={openAction}
        />
      )}
    </>
  );
}

const accountActions = {
  deactivate: [copy.accountDeactivate, copy.accountDeactivateDescription],
  reactivate: [copy.accountReactivate, copy.accountReactivateDescription],
  delete: [copy.accountDelete, copy.accountDeleteDescription],
} as const;

function AccountLifecycle({
  kind,
  account,
  close,
}: {
  kind: keyof typeof accountActions;
  account: Account;
  close: () => void;
}) {
  const refresh = useRefreshChart();
  const change = useMutation({
    mutationFn: async () => {
      if (kind === "delete") await api.deleteAccount(account.id);
      else await api.changeAccountActivity(account.id, kind === "reactivate");
    },
    meta: { inlineError: true },
    onSuccess: async () => {
      await refresh();
      close();
    },
  });
  const [title, description] = accountActions[kind];
  return (
    <Confirm
      title={title}
      description={`${account.code} · ${account.name}. ${description}`}
      close={close}
      confirm={() => change.mutate()}
      busy={change.isPending}
      error={change.error}
    />
  );
}

export function Accounts() {
  const { company, role } = useWorkspace();
  return company ? (
    <Chart key={company.id} companyId={company.id} admin={role === "admin"} />
  ) : null;
}

function Chart({ companyId, admin }: { companyId: string; admin: boolean }) {
  const [page, setPage] = useState(1);
  const [action, setAction] = useState<AccountAction | null>(null);
  const query = useQuery({
    queryKey: ["tenant", companyId, "accounts", "tree", page],
    queryFn: ({ signal }) => api.accountTree(page, signal),
  });
  const download = useMutation({
    mutationFn: api.exportAccounts,
    onSuccess: (file) => downloadFile(file, "chart-of-accounts.csv"),
  });
  const close = () => setAction(null);
  return (
    <>
      <PageHeading
        title={text.nav.accounts}
        description={label.accountsDescription}
        aside={
          <div className="flex flex-wrap gap-2">
            {admin && (
              <>
                <Button
                  variant="outline"
                  onClick={() => setAction({ kind: "templates" })}
                >
                  <Layers3 aria-hidden="true" />
                  {copy.templates}
                </Button>
                <Button
                  variant="outline"
                  onClick={() => setAction({ kind: "import" })}
                >
                  <FileSpreadsheet aria-hidden="true" />
                  {copy.import}
                </Button>
              </>
            )}
            <Button
              variant="outline"
              disabled={download.isPending}
              onClick={() => download.mutate()}
            >
              <Download aria-hidden="true" />
              {copy.export}
            </Button>
            {admin && (
              <Button onClick={() => setAction({ kind: "add" })}>
                <Plus aria-hidden="true" />
                {copy.accountAdd}
              </Button>
            )}
          </div>
        }
      />
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          {query.isPending ? (
            <Loading />
          ) : (
            <>
              {query.data.items.length ? (
                <Table
                  columns={[
                    label.name,
                    label.type,
                    copy.accountPostableLabel,
                    label.normalBalance,
                    label.status,
                    copy.actions,
                  ]}
                >
                  <ChartRows
                    key={page}
                    nodes={query.data.items}
                    admin={admin}
                    openAction={setAction}
                  />
                </Table>
              ) : (
                <p className="p-10 text-center text-sm text-muted-foreground">
                  {label.accountsEmpty}
                </p>
              )}
              <Pagination
                page={page}
                size={query.data.page_size}
                length={query.data.items.length}
                change={setPage}
              />
            </>
          )}
        </div>
      )}
      {admin && action && (
        <>
          {action.kind === "add" && <AccountEditor close={close} />}
          {action.kind === "edit" && (
            <AccountEditor account={action.account} close={close} />
          )}
          {action.kind === "templates" && (
            <Modal title={copy.templates} close={close}>
              <TemplatePicker onApplied={close} />
            </Modal>
          )}
          {action.kind === "import" && <ImportDialog close={close} />}
          {(action.kind === "delete" ||
            action.kind === "deactivate" ||
            action.kind === "reactivate") && (
            <AccountLifecycle
              kind={action.kind}
              account={action.account}
              close={close}
            />
          )}
        </>
      )}
    </>
  );
}
