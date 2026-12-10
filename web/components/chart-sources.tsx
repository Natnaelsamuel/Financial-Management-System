"use client";

import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileSpreadsheet, Layers3 } from "lucide-react";
import { toast } from "sonner";
import { Loading } from "@/components/chrome";
import {
  ErrorNotice,
  Field,
  Modal,
  Pagination,
  Table,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useWorkspace } from "@/components/workspace";
import { api, ApiError, type ImportReport } from "@/lib/api";
import { accountsCount, text } from "@/lib/i18n";

const copy = text.features;

export function useRefreshChart() {
  const { company } = useWorkspace();
  const client = useQueryClient();
  return () =>
    Promise.all([
      client.invalidateQueries({
        queryKey: ["tenant", company?.id, "accounts"],
      }),
      client.invalidateQueries({ queryKey: ["tenant", company?.id, "audit"] }),
      client.invalidateQueries({
        queryKey: ["tenant", company?.id, "reports"],
      }),
    ]);
}

function ImportResults({ report }: { report: ImportReport }) {
  const [page, setPage] = useState(1);
  const pageSize = 50;
  const rows = report.rows.slice((page - 1) * pageSize, page * pageSize);
  const status = rows.length ? copy.previewDescription : copy.importEmpty;
  return (
    <div className="space-y-2">
      <p className="text-sm text-muted-foreground" role="status">
        {report.can_import ? status : copy.rejectedRows}
      </p>
      {report.warnings.length > 0 && (
        <ul className="list-disc space-y-1 rounded-lg bg-warning/10 py-2 pr-3 pl-7 text-sm text-warning-foreground">
          {report.warnings.map((warning) => (
            <li key={warning}>{warning}</li>
          ))}
        </ul>
      )}
      {rows.length > 0 && (
        <div className="overflow-hidden rounded-lg border border-border">
          <div className="max-h-[42vh] overflow-auto">
            <Table
              columns={[
                copy.line,
                text.directory.code,
                text.directory.name,
                copy.errors,
                copy.warnings,
              ]}
            >
              {rows.map((row) => (
                <tr key={row.line}>
                  <td className="tabular-nums">{row.line}</td>
                  <td>{row.code || text.none}</td>
                  <td>{row.name || text.none}</td>
                  <td
                    className={
                      row.errors.length
                        ? "text-destructive"
                        : "text-muted-foreground"
                    }
                  >
                    {row.errors.length ? row.errors.join(". ") : text.none}
                  </td>
                  <td
                    className={
                      row.warnings.length
                        ? "text-warning-foreground"
                        : "text-muted-foreground"
                    }
                  >
                    {row.warnings.length ? row.warnings.join(". ") : text.none}
                  </td>
                </tr>
              ))}
            </Table>
          </div>
          <Pagination
            page={page}
            size={pageSize}
            length={rows.length}
            hasNext={page * pageSize < report.rows.length}
            change={setPage}
          />
        </div>
      )}
    </div>
  );
}

export function TemplatePicker({ onApplied }: { onApplied?: () => void }) {
  const { company } = useWorkspace();
  const refresh = useRefreshChart();
  const [selected, setSelected] = useState("");
  const [report, setReport] = useState<ImportReport | null>(null);
  const catalog = useQuery({
    queryKey: ["tenant", company?.id, "templates"],
    queryFn: ({ signal }) => api.templates(signal),
  });
  const apply = useMutation({
    mutationFn: api.applyTemplate,
    meta: { inlineError: true },
    onSuccess: async (result) => {
      if (!result.can_import) {
        setReport(result);
        return;
      }
      await refresh();
      toast.success(copy.templateSelected);
      onApplied?.();
    },
  });
  if (catalog.isPending) return <Loading />;
  if (catalog.isError) return <ErrorNotice error={catalog.error} />;
  return (
    <div className="space-y-4">
      <fieldset
        className="grid gap-2.5 sm:grid-cols-2"
        disabled={apply.isPending}
      >
        <legend className="mb-2 text-sm font-semibold">
          {copy.chooseTemplate}
        </legend>
        {catalog.data.map((template) => (
          <label
            key={template.key}
            className="flex cursor-pointer items-start gap-3 rounded-lg border border-border p-4 hover:bg-muted/50 has-checked:border-primary has-checked:bg-accent/60"
          >
            <input
              className="mt-1 accent-primary"
              type="radio"
              name="account-template"
              value={template.key}
              checked={selected === template.key}
              onChange={() => {
                setSelected(template.key);
                setReport(null);
                apply.reset();
              }}
            />
            <span>
              <strong className="block text-sm">{template.name}</strong>
              <span className="block text-xs text-muted-foreground">
                {template.description}
              </span>
              <span className="mt-1 block text-xs text-muted-foreground">
                {accountsCount(template.account_count)}
              </span>
              {template.is_draft && (
                <span className="block text-xs text-warning-foreground">
                  {copy.templateDraft}
                </span>
              )}
            </span>
          </label>
        ))}
      </fieldset>
      {report && <ImportResults report={report} />}
      <ErrorNotice error={apply.error} />
      <Button
        onClick={() => apply.mutate(selected)}
        disabled={!selected || apply.isPending}
      >
        <Layers3 aria-hidden="true" />
        {copy.applyTemplate}
      </Button>
    </div>
  );
}

export function ImportDialog({
  close,
  onImported,
}: {
  close: () => void;
  onImported?: () => void;
}) {
  const refresh = useRefreshChart();
  const fileId = useId();
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<ImportReport | null>(null);
  const dryRun = useMutation({
    mutationFn: (file: File) => {
      if (file.size > 2 * 1024 * 1024)
        throw new ApiError(
          400,
          "validation_failed",
          undefined,
          copy.csvTooLarge,
        );
      return api.importPreview(file);
    },
    meta: { inlineError: true },
    onSuccess: setPreview,
  });
  const confirm = useMutation({
    mutationFn: api.importAccounts,
    meta: { inlineError: true },
    onSuccess: async (report) => {
      if (!report.can_import) {
        setPreview(report);
        return;
      }
      await refresh();
      toast.success(copy.importDone);
      onImported?.();
      close();
    },
  });
  const busy = dryRun.isPending || confirm.isPending;
  return (
    <Modal title={copy.import} close={close} busy={busy} wide>
      <p className="text-sm leading-relaxed text-muted-foreground">
        {copy.importDescription}
      </p>
      <Field id={fileId} label={copy.importFile}>
        <Input
          id={fileId}
          type="file"
          accept=".csv,text/csv"
          disabled={busy}
          className="h-auto cursor-pointer py-2 file:mr-3 file:rounded-sm file:bg-accent file:px-2 file:py-1 file:text-accent-foreground"
          onChange={(event) => {
            setFile(event.target.files?.[0] ?? null);
            setPreview(null);
            dryRun.reset();
            confirm.reset();
          }}
        />
      </Field>
      {preview && <ImportResults report={preview} />}
      <ErrorNotice error={confirm.error ?? dryRun.error} />
      <div className="flex flex-wrap justify-end gap-2">
        <Button
          variant="outline"
          disabled={!file || busy}
          onClick={() => {
            if (!file) return;
            setPreview(null);
            confirm.reset();
            dryRun.mutate(file);
          }}
        >
          <FileSpreadsheet aria-hidden="true" />
          {copy.preview}
        </Button>
        <Button
          disabled={!preview?.can_import || !preview.rows.length || busy}
          onClick={() => {
            if (file) confirm.mutate(file);
          }}
        >
          {copy.confirmImport}
        </Button>
      </div>
    </Modal>
  );
}
