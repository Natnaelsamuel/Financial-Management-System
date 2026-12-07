"use client";

import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Loading } from "@/components/chrome";
import {
  ErrorNotice,
  Field,
  Modal,
  Pagination,
  Select,
  Table,
  Textarea,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading, StatusBadge } from "@/components/workspace-pages";
import {
  api,
  type CompanyReview,
  type CompanyStatus,
  type ReviewChange,
} from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { statusLabel, text } from "@/lib/i18n";

const copy = text.features;
const statuses = [
  "pending_approval",
  "trial",
  "active",
  "suspended",
  "rejected",
] as const;
const actionLabels = {
  approve: copy.approve,
  reject: copy.reject,
  suspend: copy.suspend,
  reactivate: copy.reactivate,
} as const;

function ReviewCompany({
  id,
  scope,
  close,
}: {
  id: string;
  scope: string;
  close: () => void;
}) {
  const query = useQuery({
    queryKey: ["tenant", scope, "registrations", "detail", id],
    queryFn: ({ signal }) => api.platformCompany(id, signal),
  });
  return (
    <Modal title={copy.review} close={close} wide>
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <ReviewDetails company={query.data} scope={scope} close={close} />
      )}
    </Modal>
  );
}

function ReviewDetails({
  company,
  scope,
  close,
}: {
  company: CompanyReview;
  scope: string;
  close: () => void;
}) {
  const id = useId();
  const client = useQueryClient();
  const [action, setAction] = useState<ReviewChange["action"] | null>(null);
  const [reason, setReason] = useState("");
  const [status, setStatus] = useState<"trial" | "active">("trial");
  const save = useMutation({
    mutationFn: (change: ReviewChange) => api.reviewCompany(company.id, change),
    meta: { inlineError: true },
    onSuccess: async () => {
      await Promise.all([
        client.invalidateQueries({
          queryKey: ["tenant", scope, "registrations"],
        }),
        client.invalidateQueries({ queryKey: ["tenant", scope, "audit"] }),
      ]);
      toast.success(copy.saved);
      close();
    },
  });
  const fields = [
    [text.tin, company.tin],
    [text.address, company.address],
    [text.contactPhone, company.contact_phone],
    [text.notes, company.registration_notes],
    [text.submitted, formatDate(company.created_at)],
    [copy.reviewedAt, company.reviewed_at && formatDate(company.reviewed_at)],
    [copy.memberCount, company.member_count],
    [copy.activeMemberCount, company.active_member_count],
    ...(company.rejection_reason
      ? [[copy.reason, company.rejection_reason]]
      : []),
  ] as const;
  const actions =
    company.status === "pending_approval"
      ? (["approve", "reject"] as const)
      : company.status === "suspended"
        ? (["reactivate"] as const)
        : company.status === "trial" || company.status === "active"
          ? (["suspend"] as const)
          : [];
  const invalidReason = !reason.trim() || [...reason.trim()].length > 2000;
  return (
    <>
      <div className="flex flex-wrap items-center gap-3">
        <h3 className="text-xl font-semibold tracking-tight">{company.name}</h3>
        <StatusBadge status={company.status} />
      </div>
      <dl className="grid gap-4 rounded-lg border border-border bg-canvas p-4 sm:grid-cols-2">
        {fields.map(([label, value]) => (
          <div key={label}>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-1 wrap-break-word whitespace-pre-wrap text-sm font-medium">
              {value === "" || value === null ? text.none : value}
            </dd>
          </div>
        ))}
      </dl>
      {action ? (
        <form
          className="space-y-4 border-t border-border pt-4"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            if (action === "approve") save.mutate({ action, status });
            else if (action === "reject") {
              if (!invalidReason)
                save.mutate({ action, reason: reason.trim() });
            } else save.mutate({ action });
          }}
        >
          {action === "approve" && (
            <Field id={`${id}-status`} label={copy.approveAs}>
              <Select
                id={`${id}-status`}
                value={status}
                onChange={(event) =>
                  setStatus(event.target.value as "trial" | "active")
                }
              >
                <option value="trial">{text.status.trial}</option>
                <option value="active">{text.status.active}</option>
              </Select>
            </Field>
          )}
          {action === "reject" && (
            <Field
              id={`${id}-reason`}
              label={copy.reason}
              error={
                reason && invalidReason ? copy.reasonValidation : undefined
              }
            >
              <Textarea
                id={`${id}-reason`}
                value={reason}
                maxLength={2000}
                onChange={(event) => setReason(event.target.value)}
              />
            </Field>
          )}
          {(action === "suspend" || action === "reactivate") && (
            <p className="text-sm text-muted-foreground">
              {action === "suspend"
                ? copy.suspendDescription
                : copy.reactivateDescription}
            </p>
          )}
          <ErrorNotice error={save.error} />
          <div className="flex flex-wrap justify-end gap-2">
            <Button
              variant="outline"
              disabled={save.isPending}
              onClick={() => {
                setAction(null);
                save.reset();
              }}
            >
              {copy.cancel}
            </Button>
            <Button
              type="submit"
              disabled={
                save.isPending || (action === "reject" && invalidReason)
              }
            >
              {actionLabels[action]}
            </Button>
          </div>
        </form>
      ) : (
        <div className="flex flex-wrap justify-end gap-2">
          {actions.map((next) => (
            <Button
              key={next}
              variant={
                next === "reject" || next === "suspend" ? "outline" : "default"
              }
              onClick={() => setAction(next)}
            >
              {actionLabels[next]}
            </Button>
          ))}
        </div>
      )}
    </>
  );
}

export function PlatformCompanies() {
  const { user } = useWorkspace();
  const [status, setStatus] = useState<CompanyStatus | "">("pending_approval");
  const [page, setPage] = useState(1);
  const [selected, setSelected] = useState<string | null>(null);
  const id = useId();
  const query = useQuery({
    queryKey: ["tenant", user.id, "registrations", page, status],
    queryFn: ({ signal }) =>
      api.platformCompanies(page, signal, status || undefined),
  });
  return (
    <>
      <PageHeading
        title={copy.approvalQueue}
        description={text.directory.platformCompaniesDescription}
        aside={
          <Field id={id} label={text.directory.status}>
            <Select
              id={id}
              value={status}
              onChange={(event) => {
                setStatus(event.target.value as CompanyStatus | "");
                setPage(1);
              }}
            >
              <option value="">{copy.allStatuses}</option>
              {statuses.map((value) => (
                <option key={value} value={value}>
                  {statusLabel(value)}
                </option>
              ))}
            </Select>
          </Field>
        }
      />
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          {query.data.items.length ? (
            <Table
              columns={[
                text.companyName,
                text.tin,
                text.submitted,
                text.directory.status,
                copy.actions,
              ]}
            >
              {query.data.items.map((company) => (
                <tr key={company.id} className="hover:bg-muted/40">
                  <td className="font-semibold">{company.name}</td>
                  <td>{company.tin || text.none}</td>
                  <td>{formatDate(company.created_at)}</td>
                  <td>
                    <StatusBadge status={company.status} />
                  </td>
                  <td>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => setSelected(company.id)}
                    >
                      {copy.review}
                    </Button>
                  </td>
                </tr>
              ))}
            </Table>
          ) : (
            <p className="p-10 text-center text-sm text-muted-foreground">
              {copy.approvalQueueEmpty}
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
        <ReviewCompany
          id={selected}
          scope={user.id}
          close={() => setSelected(null)}
        />
      )}
    </>
  );
}
