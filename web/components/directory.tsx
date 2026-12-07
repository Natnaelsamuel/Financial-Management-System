"use client";

import { useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, ListFilter } from "lucide-react";
import { Loading } from "@/components/chrome";
import { Button } from "@/components/ui/button";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading, StatusBadge } from "@/components/workspace-pages";
import { api, type Page } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { numberedPage, text } from "@/lib/i18n";

type DirectoryProps<T> = {
  name: string;
  title: string;
  description: string;
  empty: string;
  columns: string[];
  load: (page: number, signal: AbortSignal) => Promise<Page<T>>;
  cells: (item: T) => ReactNode[];
};

function Directory<T extends { id: string }>({
  name,
  title,
  description,
  empty,
  columns,
  load,
  cells,
}: DirectoryProps<T>) {
  const { company, user } = useWorkspace();
  const [page, setPage] = useState(1);
  const scope = company?.id ?? user.id;
  const query = useQuery({
    queryKey: ["tenant", scope, name, page],
    queryFn: ({ signal }) => load(page, signal),
  });

  return (
    <>
      <PageHeading title={title} description={description} />
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="rounded-xl border border-border bg-card shadow-xs">
          {query.isPending ? (
            <Loading />
          ) : query.data.items.length ? (
            <div className="overflow-x-auto rounded-t-xl">
              <table className="w-full border-collapse text-left text-sm">
                <thead className="bg-muted/60 text-xs text-muted-foreground">
                  <tr>
                    {columns.map((column) => (
                      <th
                        key={column}
                        scope="col"
                        className="px-5 py-3.5 font-semibold"
                      >
                        {column}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {query.data.items.map((item) => (
                    <tr
                      key={item.id}
                      className="border-t border-border hover:bg-muted/35"
                    >
                      {cells(item).map((cell, index) => (
                        <td
                          key={columns[index]}
                          className="px-5 py-4 align-middle first:font-semibold"
                        >
                          {cell}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <div className="flex items-center justify-center gap-2 px-6 py-12 text-sm text-muted-foreground">
              <ListFilter className="size-4" aria-hidden="true" />
              {empty}
            </div>
          )}
          {!query.isPending &&
            (page > 1 || query.data.items.length >= query.data.page_size) && (
              <div className="flex items-center justify-between gap-3 border-t border-border px-4 py-3 text-xs text-muted-foreground">
                <span>{numberedPage(page)}</span>
                <div className="flex gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={page <= 1}
                    onClick={() => setPage(page - 1)}
                  >
                    <ChevronLeft aria-hidden="true" />
                    {text.previous}
                  </Button>
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={query.data.items.length < query.data.page_size}
                    onClick={() => setPage(page + 1)}
                  >
                    {text.next}
                    <ChevronRight aria-hidden="true" />
                  </Button>
                </div>
              </div>
            )}
        </div>
      )}
    </>
  );
}

const label = text.directory;

export function AccountsDirectory() {
  const { company } = useWorkspace();
  return (
    <Directory
      key={company?.id}
      name="accounts"
      title={text.nav.accounts}
      description={label.accountsDescription}
      empty={label.accountsEmpty}
      load={api.accounts}
      columns={[
        label.code,
        label.name,
        label.type,
        label.normalBalance,
        label.status,
      ]}
      cells={(account) => [
        <span className="font-mono" key={account.id}>
          {account.code}
        </span>,
        account.name,
        text.accountTypes[account.type],
        text.balances[account.normal_balance],
        <StatusBadge
          status={account.is_active ? "active" : "disabled"}
          key={account.id}
        />,
      ]}
    />
  );
}

export function TeamDirectory() {
  const { company } = useWorkspace();
  return (
    <Directory
      key={company?.id}
      name="team"
      title={text.nav.team}
      description={label.teamDescription}
      empty={label.teamEmpty}
      load={api.team}
      columns={[label.name, text.auth.email, label.role, label.status]}
      cells={(member) => [
        member.name,
        member.email,
        text.roles[member.role],
        <StatusBadge status={member.status} key={member.id} />,
      ]}
    />
  );
}

export function AuditDirectory({ platform = false }: { platform?: boolean }) {
  const { company } = useWorkspace();
  return (
    <Directory
      key={company?.id ?? "platform"}
      name={platform ? "platform-audit" : "audit"}
      title={text.nav.audit}
      description={
        platform ? label.platformAuditDescription : label.auditDescription
      }
      empty={label.auditEmpty}
      load={platform ? api.platformAudit : api.audit}
      columns={[label.action, label.actor, label.entity, label.occurred]}
      cells={(entry) => [
        <span className="capitalize" key={entry.id}>
          {entry.action.replaceAll("_", " ")}
        </span>,
        entry.actor_email || text.none,
        entry.entity_type.replaceAll("_", " "),
        formatDate(entry.occurred_at, { includeTime: true }),
      ]}
    />
  );
}

export function PlatformDirectory() {
  return (
    <Directory
      name="platform-companies"
      title={text.nav.platformCompanies}
      description={label.platformCompaniesDescription}
      empty={label.platformCompaniesEmpty}
      load={api.platformCompanies}
      columns={[label.name, text.tin, text.submitted, label.status]}
      cells={(company) => [
        company.name,
        company.tin || text.none,
        formatDate(company.created_at),
        <StatusBadge status={company.status} key={company.id} />,
      ]}
    />
  );
}
