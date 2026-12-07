"use client";

import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { UserPlus } from "lucide-react";
import { toast } from "sonner";
import { Loading } from "@/components/chrome";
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
import { api, type Invitation, type Role, type TeamMember } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";

const copy = text.features;
const roles = ["finance", "admin"] as const;
const inviteSchema = z.object({
  email: z
    .string()
    .trim()
    .email(text.validation.email)
    .max(254, text.validation.email),
  role: z.enum(roles),
});

function useTeamRefresh() {
  const client = useQueryClient();
  const { company } = useWorkspace();
  return async () => {
    await Promise.all([
      client.invalidateQueries({ queryKey: ["tenant", company?.id, "team"] }),
      client.invalidateQueries({ queryKey: ["tenant", company?.id, "audit"] }),
      client.invalidateQueries({ queryKey: ["workspace"] }),
    ]);
  };
}

function InviteMember({ close }: { close: () => void }) {
  const id = useId();
  const refresh = useTeamRefresh();
  const form = useForm<z.infer<typeof inviteSchema>>({
    resolver: zodResolver(inviteSchema),
    defaultValues: { email: "", role: "finance" },
  });
  const send = useMutation({
    mutationFn: api.invite,
    meta: { inlineError: true },
    onSuccess: async () => {
      await refresh();
      toast.success(copy.invited);
      close();
    },
  });
  return (
    <Modal title={copy.invite} close={close} busy={send.isPending}>
      <p className="text-sm text-muted-foreground">{copy.inviteDescription}</p>
      <form
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit((value) => send.mutate(value))}
      >
        <Field
          id={`${id}-email`}
          label={text.auth.email}
          error={form.formState.errors.email?.message}
        >
          <Input
            id={`${id}-email`}
            type="email"
            aria-invalid={!!form.formState.errors.email}
            aria-describedby={
              form.formState.errors.email ? `${id}-email-error` : undefined
            }
            {...form.register("email")}
          />
        </Field>
        <Field id={`${id}-role`} label={text.directory.role}>
          <Select id={`${id}-role`} {...form.register("role")}>
            {roles.map((role) => (
              <option key={role} value={role}>
                {text.roles[role]}
              </option>
            ))}
          </Select>
        </Field>
        <ErrorNotice error={send.error} />
        <div className="flex justify-end gap-2">
          <Button variant="outline" disabled={send.isPending} onClick={close}>
            {copy.cancel}
          </Button>
          <Button type="submit" disabled={send.isPending}>
            {copy.sendInvite}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function MemberRole({
  member,
  close,
}: {
  member: TeamMember;
  close: () => void;
}) {
  const refresh = useTeamRefresh();
  const id = useId();
  const [role, setRole] = useState<Role>(member.role);
  const save = useMutation({
    mutationFn: () => api.updateMember(member.id, { role }),
    meta: { inlineError: true },
    onSuccess: async () => {
      await refresh();
      close();
    },
  });
  return (
    <Modal title={copy.roleChange} close={close} busy={save.isPending}>
      <p className="text-sm text-muted-foreground">
        {member.name} · {member.email}
      </p>
      <Field id={id} label={text.directory.role}>
        <Select
          id={id}
          value={role}
          onChange={(event) => setRole(event.target.value as Role)}
        >
          {roles.map((item) => (
            <option key={item} value={item}>
              {text.roles[item]}
            </option>
          ))}
        </Select>
      </Field>
      <ErrorNotice error={save.error} />
      <div className="flex justify-end gap-2">
        <Button variant="outline" disabled={save.isPending} onClick={close}>
          {copy.cancel}
        </Button>
        <Button
          disabled={role === member.role || save.isPending}
          onClick={() => save.mutate()}
        >
          {copy.save}
        </Button>
      </div>
    </Modal>
  );
}

type ConfirmAction =
  | { kind: "disable"; member: TeamMember }
  | { kind: "revoke"; invite: Invitation };
type TeamAction =
  ConfirmAction | { kind: "invite" } | { kind: "role"; member: TeamMember };

function ConfirmTeamAction({
  action,
  close,
}: {
  action: ConfirmAction;
  close: () => void;
}) {
  const refresh = useTeamRefresh();
  const save = useMutation({
    mutationFn: async () => {
      if (action.kind === "revoke")
        await api.revokeInvitation(action.invite.id);
      else await api.updateMember(action.member.id, { status: "disabled" });
    },
    meta: { inlineError: true },
    onSuccess: async () => {
      await refresh();
      close();
    },
  });
  return (
    <Confirm
      title={action.kind === "revoke" ? copy.revoke : copy.disable}
      description={
        action.kind === "revoke"
          ? `${action.invite.email}. ${copy.revokeDescription}`
          : `${action.member.name}. ${copy.disableDescription}`
      }
      close={close}
      confirm={() => save.mutate()}
      busy={save.isPending}
      error={save.error}
    />
  );
}

export function TeamManagement() {
  const { company } = useWorkspace();
  return company ? <Team key={company.id} companyId={company.id} /> : null;
}

function Team({ companyId }: { companyId: string }) {
  const [page, setPage] = useState(1);
  const [invitationPage, setInvitationPage] = useState(1);
  const [action, setAction] = useState<TeamAction | null>(null);
  const members = useQuery({
    queryKey: ["tenant", companyId, "team", "members", page],
    queryFn: ({ signal }) => api.team(page, signal),
  });
  const invitations = useQuery({
    queryKey: ["tenant", companyId, "team", "invitations", invitationPage],
    queryFn: ({ signal }) => api.invitations(invitationPage, signal),
  });
  const close = () => setAction(null);
  return (
    <>
      <PageHeading
        title={text.nav.team}
        description={text.directory.teamDescription}
        aside={
          <Button onClick={() => setAction({ kind: "invite" })}>
            <UserPlus aria-hidden="true" />
            {copy.invite}
          </Button>
        }
      />
      <div className="space-y-6">
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <h2 className="px-4 py-4 text-base font-semibold">{copy.members}</h2>
          {members.isPending ? (
            <Loading />
          ) : members.isError ? (
            <ErrorState
              error={members.error}
              retry={() => void members.refetch()}
            />
          ) : (
            <>
              {members.data.items.length ? (
                <Table
                  columns={[
                    text.directory.name,
                    text.auth.email,
                    text.directory.role,
                    text.directory.status,
                    copy.actions,
                  ]}
                >
                  {members.data.items.map((member) => (
                    <tr key={member.id}>
                      <td className="font-semibold">{member.name}</td>
                      <td>{member.email}</td>
                      <td>{text.roles[member.role]}</td>
                      <td>
                        <StatusBadge status={member.status} />
                      </td>
                      <td>
                        {member.status === "active" ? (
                          <div className="flex flex-wrap gap-1">
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() =>
                                setAction({ kind: "role", member })
                              }
                            >
                              {copy.roleChange}
                            </Button>
                            <Button
                              variant="ghost"
                              size="sm"
                              className="text-destructive"
                              onClick={() =>
                                setAction({ kind: "disable", member })
                              }
                            >
                              {copy.disable}
                            </Button>
                          </div>
                        ) : (
                          text.none
                        )}
                      </td>
                    </tr>
                  ))}
                </Table>
              ) : (
                <p className="p-6 text-sm text-muted-foreground">
                  {text.directory.teamEmpty}
                </p>
              )}
              <Pagination
                page={page}
                size={members.data.page_size}
                length={members.data.items.length}
                change={setPage}
              />
            </>
          )}
        </section>
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <h2 className="px-4 py-4 text-base font-semibold">
            {copy.invitations}
          </h2>
          {invitations.isPending ? (
            <Loading />
          ) : invitations.isError ? (
            <ErrorState
              error={invitations.error}
              retry={() => void invitations.refetch()}
            />
          ) : (
            <>
              {invitations.data.items.length ? (
                <Table
                  columns={[
                    text.auth.email,
                    text.directory.role,
                    copy.expires,
                    copy.actions,
                  ]}
                >
                  {invitations.data.items.map((invite) => (
                    <tr key={invite.id}>
                      <td className="font-semibold">{invite.email}</td>
                      <td>{text.roles[invite.role]}</td>
                      <td>{formatDate(invite.expires_at)}</td>
                      <td>
                        <Button
                          size="sm"
                          variant="ghost"
                          className="text-destructive"
                          onClick={() => setAction({ kind: "revoke", invite })}
                        >
                          {copy.revoke}
                        </Button>
                      </td>
                    </tr>
                  ))}
                </Table>
              ) : (
                <p className="p-6 text-sm text-muted-foreground">
                  {copy.invitationsEmpty}
                </p>
              )}
              <Pagination
                page={invitationPage}
                size={invitations.data.page_size}
                length={invitations.data.items.length}
                change={setInvitationPage}
              />
            </>
          )}
        </section>
      </div>
      {action?.kind === "invite" && <InviteMember close={close} />}
      {action?.kind === "role" && (
        <MemberRole member={action.member} close={close} />
      )}
      {(action?.kind === "disable" || action?.kind === "revoke") && (
        <ConfirmTeamAction action={action} close={close} />
      )}
    </>
  );
}
