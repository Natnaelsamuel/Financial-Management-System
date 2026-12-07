"use client";

import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileSpreadsheet, Layers3 } from "lucide-react";
import { toast } from "sonner";
import { Loading } from "@/components/chrome";
import { ErrorNotice, Field, Modal, Table } from "@/components/feature-ui";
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
    ]);
}

function ImportResults({ report }: { report: ImportReport }) {
  return (
    <div className="space-y-2">
      <p className="text-sm text-muted-foreground" role="status">
        {report.can_import ? copy.previewDescription : copy.rejectedRows}
      </p>
      <div className="max-h-[42vh] overflow-auto rounded-lg border border-border">
        <Table
          columns={[
            copy.line,
            text.directory.code,
            text.directory.name,
            copy.errors,
            copy.warnings,
          ]}
        >
          {report.rows.map((row) => (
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
              <span className="text-xs text-muted-foreground">
                {accountsCount(template.account_count)}
              </span>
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

async function readCSV(file: File) {
  if (file.size > 256 * 1024)
    throw new ApiError(400, "validation_failed", undefined, copy.csvInvalid);
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(
      await file.arrayBuffer(),
    );
  } catch {
    throw new ApiError(400, "validation_failed", undefined, copy.csvInvalid);
  }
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
  const [preview, setPreview] = useState<{
    csv: string;
    report: ImportReport;
  } | null>(null);
  const dryRun = useMutation({
    mutationFn: async (file: File) => {
      const csv = await readCSV(file);
      return { csv, report: await api.importPreview(csv) };
    },
    meta: { inlineError: true },
    onSuccess: setPreview,
  });
  const confirm = useMutation({
    mutationFn: api.importAccounts,
    meta: { inlineError: true },
    onSuccess: async (report, csv) => {
      if (!report.can_import) {
        setPreview({ csv, report });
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
      {preview && <ImportResults report={preview.report} />}
      <ErrorNotice error={confirm.error ?? dryRun.error} />
      <div className="flex flex-wrap justify-end gap-2">
        <Button
          variant="outline"
          disabled={!file || busy}
          onClick={() => {
            if (file) dryRun.mutate(file);
          }}
        >
          <FileSpreadsheet aria-hidden="true" />
          {copy.preview}
        </Button>
        <Button
          disabled={!preview?.report.can_import || busy}
          onClick={() => {
            if (preview) confirm.mutate(preview.csv);
          }}
        >
          {copy.confirmImport}
        </Button>
      </div>
    </Modal>
  );
}
