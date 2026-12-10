"use client";

import { useId, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Filter } from "lucide-react";
import { Loading } from "@/components/chrome";
import { Field, Modal, Pagination, Table } from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import { api, type AuditEntry, type AuditFilters } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";

const copy = text.features;
const label = text.directory;
const filterFields = [
  ["user_id", copy.userId, "text"],
  ["action", label.action, "text"],
  ["entity_type", label.entity, "text"],
  ["entity_id", copy.entityId, "text"],
  ["from", copy.fromDate, "date"],
  ["to", copy.toDate, "date"],
] as const;

function AuditFilterForm({
  platform,
  update,
}: {
  platform: boolean;
  update: (filter: AuditFilters) => void;
}) {
  const id = useId();
  const fields = platform
    ? [...filterFields, ["company_id", copy.companyId, "text"] as const]
    : filterFields;
  return (
    <details className="mb-4 rounded-xl border border-border bg-card px-4 py-3">
      <summary className="w-fit cursor-pointer text-sm font-semibold">
        <Filter aria-hidden="true" className="mx-1 inline size-4" />
        {copy.filters}
      </summary>
      <form
        className="mt-4 space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          const data = new FormData(event.currentTarget);
          update(
            Object.fromEntries(
              fields.map(([key]) => [key, String(data.get(key) ?? "").trim()]),
            ) as AuditFilters,
          );
        }}
        onReset={() => update({})}
      >
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {fields.map(([key, name, type]) => (
            <Field key={key} id={`${id}-${key}`} label={name}>
              <Input
                id={`${id}-${key}`}
                name={key}
                type={type}
                maxLength={100}
              />
            </Field>
          ))}
        </div>
        <div className="flex flex-wrap gap-2">
          <Button type="submit" size="sm">
            {copy.applyFilters}
          </Button>
          <Button type="reset" variant="outline" size="sm">
            {copy.clearFilters}
          </Button>
        </div>
      </form>
    </details>
  );
}

function snapshotValue(value: unknown) {
  if (value === undefined || value === null || value === "") return text.none;
  if (typeof value === "string") return value;
  return JSON.stringify(value, null, 2);
}

function AuditDetails({
  entry,
  close,
}: {
  entry: AuditEntry;
  close: () => void;
}) {
  const before = entry.before ?? {};
  const after = entry.after ?? {};
  const changed = [...new Set([...Object.keys(before), ...Object.keys(after)])]
    .sort()
    .filter(
      (field) => JSON.stringify(before[field]) !== JSON.stringify(after[field]),
    );
  return (
    <Modal title={copy.auditDetails} close={close} wide>
      <dl className="grid gap-3 rounded-lg border border-border bg-canvas p-4 sm:grid-cols-2">
        <div>
          <dt className="text-xs text-muted-foreground">{label.action}</dt>
          <dd className="text-sm font-semibold capitalize">
            {entry.action.replaceAll("_", " ")}
          </dd>
        </div>
        <div>
          <dt className="text-xs text-muted-foreground">{label.actor}</dt>
          <dd className="wrap-break-word text-sm font-semibold">
            {entry.actor_email || text.none}
          </dd>
        </div>
        <div>
          <dt className="text-xs text-muted-foreground">{label.occurred}</dt>
          <dd className="text-sm">
            {formatDate(entry.occurred_at, { includeTime: true })}
          </dd>
        </div>
        <div>
          <dt className="text-xs text-muted-foreground">{copy.entityId}</dt>
          <dd className="wrap-break-word text-sm">
            {entry.entity_id ?? text.none}
          </dd>
        </div>
      </dl>
      {changed.length ? (
        <div className="overflow-hidden rounded-lg border border-border">
          <Table columns={[copy.field, copy.before, copy.after]}>
            {changed.map((field) => (
              <tr key={field}>
                <td className="font-medium capitalize">
                  {field.replaceAll("_", " ")}
                </td>
                <td className="max-w-70 bg-danger/35 wrap-break-word whitespace-pre-wrap">
                  {snapshotValue(before[field])}
                </td>
                <td className="max-w-70 bg-accent/55 wrap-break-word whitespace-pre-wrap">
                  {snapshotValue(after[field])}
                </td>
              </tr>
            ))}
          </Table>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">{copy.noChanges}</p>
      )}
    </Modal>
  );
}

export function AuditLog({ platform = false }: { platform?: boolean }) {
  const { company, user } = useWorkspace();
  const scope = platform ? user.id : company?.id;
  return scope ? (
    <AuditHistory key={scope} scope={scope} platform={platform} />
  ) : null;
}

export function JournalAuditHistory({
  scope,
  entryId,
}: {
  scope: string;
  entryId: string;
}) {
  return (
    <AuditHistory
      key={entryId}
      scope={scope}
      platform={false}
      entryId={entryId}
    />
  );
}

function AuditHistory({
  scope,
  platform,
  entryId,
}: {
  scope: string;
  platform: boolean;
  entryId?: string;
}) {
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<AuditFilters>({});
  const [selected, setSelected] = useState<AuditEntry | null>(null);
  const currentFilters = entryId
    ? { entity_type: "journal_entry", entity_id: entryId }
    : filters;
  const query = useQuery({
    queryKey: ["tenant", scope, "audit", page, currentFilters],
    queryFn: ({ signal }) =>
      (platform ? api.platformAudit : api.audit)(page, signal, currentFilters),
  });
  return (
    <>
      {entryId ? (
        <h2 className="mb-3 text-lg font-semibold">Audit history</h2>
      ) : (
        <>
          <PageHeading
            title={text.nav.audit}
            description={
              platform ? label.platformAuditDescription : label.auditDescription
            }
          />
          <AuditFilterForm
            platform={platform}
            update={(next) => {
              setFilters(next);
              setPage(1);
            }}
          />
        </>
      )}
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          {query.data.items.length ? (
            <Table
              columns={[
                label.action,
                label.actor,
                label.entity,
                label.occurred,
                copy.details,
              ]}
            >
              {query.data.items.map((entry) => (
                <tr key={entry.id} className="hover:bg-muted/40">
                  <td className="font-semibold capitalize">
                    {entry.action.replaceAll("_", " ")}
                  </td>
                  <td>{entry.actor_email || text.none}</td>
                  <td className="capitalize">
                    {entry.entity_type.replaceAll("_", " ")}
                  </td>
                  <td className="whitespace-nowrap">
                    {formatDate(entry.occurred_at, { includeTime: true })}
                  </td>
                  <td>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setSelected(entry)}
                    >
                      {copy.viewChanges}
                    </Button>
                  </td>
                </tr>
              ))}
            </Table>
          ) : (
            <p className="p-10 text-center text-sm text-muted-foreground">
              {label.auditEmpty}
            </p>
          )}
          <Pagination
            page={page}
            size={query.data.page_size}
            length={query.data.items.length}
            change={setPage}
          />
        </div>
      )}
      {selected && (
        <AuditDetails entry={selected} close={() => setSelected(null)} />
      )}
    </>
  );
}
