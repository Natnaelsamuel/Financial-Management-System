"use client";

import Link from "next/link";
import { useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Trash2, Upload } from "lucide-react";
import { toast } from "sonner";
import { refreshJournal } from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import {
  Confirm,
  ErrorNotice,
  Field,
  Pagination,
  Panel,
  Select,
  Table,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import {
  api,
  type BankStatement,
  type StatementImportResult,
  type StatementMapping,
} from "@/lib/api";
import { formatDate } from "@/lib/dates";
import {
  bankAccountReconciliationsPath,
  bankAccountRegisterPath,
  routes,
} from "@/lib/routes";
import { cn } from "@/lib/utils";

const defaultMapping: StatementMapping = {
  date_column: "",
  date_format: "YYYY-MM-DD",
  description_column: "",
  reference_column: "",
  amount_column: "",
  debit_column: "",
  credit_column: "",
  balance_column: "",
  decimal_separator: ".",
  thousands_separator: "",
};

function parseCsvPreview(raw: string): { headers: string[]; rows: string[][] } {
  const lines = raw
    .replace(/^\uFEFF/, "")
    .split(/\r?\n/)
    .filter((l) => l.trim().length > 0)
    .slice(0, 6);
  const splitLine = (line: string) => {
    const out: string[] = [];
    let cur = "";
    let inQuotes = false;
    for (let i = 0; i < line.length; i++) {
      const ch = line[i];
      if (ch === '"') {
        if (inQuotes && line[i + 1] === '"') {
          cur += '"';
          i++;
        } else {
          inQuotes = !inQuotes;
        }
      } else if (ch === "," && !inQuotes) {
        out.push(cur.trim());
        cur = "";
      } else {
        cur += ch;
      }
    }
    out.push(cur.trim());
    return out;
  };
  if (lines.length === 0) return { headers: [], rows: [] };
  return {
    headers: splitLine(lines[0]),
    rows: lines.slice(1).map(splitLine),
  };
}

export function BankStatementsPage({ id }: { id: string }) {
  const { company } = useWorkspace();
  if (!company) return null;
  return (
    <BankStatementsBody
      key={`${company.id}:${id}`}
      companyId={company.id}
      id={id}
    />
  );
}

function BankStatementsBody({
  companyId,
  id,
}: {
  companyId: string;
  id: string;
}) {
  const client = useQueryClient();
  const [page, setPage] = useState(1);
  const [selectedStmtId, setSelectedStmtId] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<BankStatement | null>(null);

  const [file, setFile] = useState<File | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [localPreview, setLocalPreview] = useState<{
    headers: string[];
    rows: string[][];
  } | null>(null);
  const [mappingOverride, setMappingOverride] =
    useState<StatementMapping | null>(null);
  const [amountModeOverride, setAmountModeOverride] = useState<
    "single" | "split" | null
  >(null);
  const [openingBalance, setOpeningBalance] = useState("");
  const [closingBalance, setClosingBalance] = useState("");
  const [dryRunResult, setDryRunResult] =
    useState<StatementImportResult | null>(null);

  const accountQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "detail", id],
    queryFn: ({ signal }) => api.bankAccount(id, signal),
  });
  const listQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-statements", "list", id, page],
    queryFn: ({ signal }) => api.bankStatements(id, page, signal),
  });
  const detailQuery = useQuery({
    queryKey: [
      "tenant",
      companyId,
      "bank-statements",
      "detail",
      selectedStmtId,
    ],
    queryFn: ({ signal }) => api.bankStatement(selectedStmtId!, 1, signal, 100),
    enabled: Boolean(selectedStmtId),
  });

  const savedProfile = accountQuery.data?.import_profile ?? null;
  const mapping = useMemo<StatementMapping>(
    () =>
      mappingOverride ??
      (savedProfile ? { ...defaultMapping, ...savedProfile } : defaultMapping),
    [mappingOverride, savedProfile],
  );
  const amountMode =
    amountModeOverride ??
    (savedProfile && (savedProfile.debit_column || savedProfile.credit_column)
      ? "split"
      : "single");

  const effectiveMapping = useMemo<StatementMapping>(
    () =>
      amountMode === "single"
        ? { ...mapping, debit_column: "", credit_column: "" }
        : { ...mapping, amount_column: "" },
    [mapping, amountMode],
  );

  const saveProfileMutation = useMutation({
    mutationFn: () => api.saveImportProfile(id, effectiveMapping),
    onSuccess: async () => {
      toast.success("Import profile saved.");
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "bank-accounts"],
      });
    },
    meta: { inlineError: true },
  });

  const previewMutation = useMutation({
    mutationFn: async () => {
      if (!file) throw new Error("Choose a CSV file first.");
      return api.importBankStatement(id, file, effectiveMapping, {
        dryRun: true,
        openingBalance,
        closingBalance,
      });
    },
    onSuccess: (res) => {
      setDryRunResult(res);
    },
    meta: { inlineError: true },
  });

  const confirmMutation = useMutation({
    mutationFn: async () => {
      if (!file) throw new Error("Choose a CSV file first.");
      return api.importBankStatement(id, file, effectiveMapping, {
        dryRun: false,
        openingBalance,
        closingBalance,
      });
    },
    onSuccess: async (res) => {
      toast.success(`Imported ${res.imported_count} statement line(s).`);
      setDryRunResult(null);
      setFile(null);
      if (fileInputRef.current) fileInputRef.current.value = "";
      setLocalPreview(null);
      if (res.statement) setSelectedStmtId(res.statement.id);
      await refreshJournal(client, companyId);
    },
    meta: { inlineError: true },
  });

  const lineStatusMutation = useMutation({
    mutationFn: ({
      lineId,
      status,
    }: {
      lineId: string;
      status: "ignored" | "unmatched";
    }) => api.updateStatementLineStatus(lineId, status),
    onSuccess: async () => {
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "bank-statements"],
      });
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "reconciliations"],
      });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (stmtId: string) => api.deleteBankStatement(stmtId),
    onSuccess: async (_res, stmtId) => {
      toast.success("Statement deleted.");
      if (selectedStmtId === stmtId) setSelectedStmtId(null);
      setDeleteTarget(null);
      await refreshJournal(client, companyId);
    },
    meta: { inlineError: true },
  });

  function updateField<K extends keyof StatementMapping>(
    key: K,
    value: StatementMapping[K],
  ) {
    setDryRunResult(null);
    setMappingOverride((prev) => ({
      ...(prev ?? mapping),
      [key]: value,
    }));
  }

  async function handleFileChange(nextFile: File | null) {
    setFile(nextFile);
    setDryRunResult(null);
    if (!nextFile) {
      setLocalPreview(null);
      return;
    }
    const textSlice = await nextFile.slice(0, 64 * 1024).text();
    const parsed = parseCsvPreview(textSlice);
    setLocalPreview(parsed);
  }

  if (accountQuery.isPending) return <Loading />;
  if (accountQuery.isError) {
    return (
      <ErrorState
        error={accountQuery.error}
        retry={() => void accountQuery.refetch()}
      />
    );
  }

  const acct = accountQuery.data;
  const canConfirm = Boolean(
    file &&
    dryRunResult &&
    dryRunResult.row_errors.length === 0 &&
    !confirmMutation.isPending,
  );

  return (
    <div className="space-y-6">
      <PageHeading
        title="Bank statements"
        description={`${acct.name} · Upload CSV bank statements with a saved column mapping.`}
        aside={
          <div className="flex flex-wrap gap-2">
            <Button asChild size="sm" variant="outline">
              <Link href={bankAccountReconciliationsPath(id)}>
                Reconciliations
              </Link>
            </Button>
            <Button asChild size="sm" variant="outline">
              <Link href={bankAccountRegisterPath(id)}>Register</Link>
            </Button>
            <Button asChild size="sm" variant="outline">
              <Link href={routes.bankAccounts}>
                <ArrowLeft aria-hidden="true" />
                Back
              </Link>
            </Button>
          </div>
        }
      />

      {acct.kind !== "bank" ? (
        <Panel>
          <p className="text-sm text-muted-foreground">
            Cash accounts do not support bank statements.
          </p>
        </Panel>
      ) : (
        <>
          <Panel className="space-y-5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-lg font-semibold">Import statement CSV</h2>
              {acct.import_profile && (
                <span className="inline-flex rounded-full bg-accent px-2.5 py-1 text-xs font-semibold text-accent-foreground">
                  Saved profile loaded
                </span>
              )}
            </div>

            <div className="grid gap-4 md:grid-cols-3">
              <Field id="stmt-file" label="CSV file">
                <Input
                  ref={fileInputRef}
                  id="stmt-file"
                  type="file"
                  accept=".csv,text/csv"
                  onChange={(e) =>
                    void handleFileChange(e.target.files?.[0] ?? null)
                  }
                />
              </Field>
              <Field id="stmt-opening" label="Opening balance (optional)">
                <Input
                  id="stmt-opening"
                  value={openingBalance}
                  onChange={(e) => {
                    setDryRunResult(null);
                    setOpeningBalance(e.target.value);
                  }}
                  placeholder="0.00"
                />
              </Field>
              <Field id="stmt-closing" label="Closing balance (optional)">
                <Input
                  id="stmt-closing"
                  value={closingBalance}
                  onChange={(e) => {
                    setDryRunResult(null);
                    setClosingBalance(e.target.value);
                  }}
                  placeholder="0.00"
                />
              </Field>
            </div>

            {localPreview && localPreview.headers.length > 0 && (
              <div className="overflow-x-auto rounded-lg border border-border bg-canvas p-3">
                <p className="mb-2 text-xs font-semibold text-muted-foreground">
                  Detected CSV preview ({localPreview.headers.join(", ")})
                </p>
                <table className="w-full text-left text-xs">
                  <thead>
                    <tr className="border-b border-border text-muted-foreground">
                      {localPreview.headers.map((h, i) => (
                        <th key={`${h}-${i}`} className="px-2 py-1 font-medium">
                          {h || `Col ${i + 1}`}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {localPreview.rows.map((r, ri) => (
                      <tr key={ri} className="border-b border-border/50">
                        {localPreview.headers.map((_, ci) => (
                          <td key={ci} className="px-2 py-1 tabular-nums">
                            {r[ci] ?? ""}
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}

            <div className="space-y-4">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-xs font-semibold text-muted-foreground">
                  Amount format:
                </span>
                <Button
                  type="button"
                  size="sm"
                  variant={amountMode === "single" ? "default" : "outline"}
                  onClick={() => {
                    setDryRunResult(null);
                    setAmountModeOverride("single");
                  }}
                >
                  Single signed column
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant={amountMode === "split" ? "default" : "outline"}
                  onClick={() => {
                    setDryRunResult(null);
                    setAmountModeOverride("split");
                  }}
                >
                  Debit &amp; credit columns
                </Button>
              </div>

              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <Field id="map-date-col" label="Date column">
                  <Input
                    id="map-date-col"
                    value={mapping.date_column}
                    onChange={(e) => updateField("date_column", e.target.value)}
                    placeholder="Date"
                  />
                </Field>
                <Field id="map-date-fmt" label="Date format">
                  <Select
                    id="map-date-fmt"
                    value={mapping.date_format}
                    onChange={(e) =>
                      updateField(
                        "date_format",
                        e.target.value as StatementMapping["date_format"],
                      )
                    }
                  >
                    <option value="YYYY-MM-DD">YYYY-MM-DD</option>
                    <option value="DD/MM/YYYY">DD/MM/YYYY</option>
                    <option value="MM/DD/YYYY">MM/DD/YYYY</option>
                  </Select>
                </Field>
                <Field id="map-desc-col" label="Description column">
                  <Input
                    id="map-desc-col"
                    value={mapping.description_column}
                    onChange={(e) =>
                      updateField("description_column", e.target.value)
                    }
                    placeholder="Description"
                  />
                </Field>
                <Field id="map-ref-col" label="Reference column">
                  <Input
                    id="map-ref-col"
                    value={mapping.reference_column}
                    onChange={(e) =>
                      updateField("reference_column", e.target.value)
                    }
                    placeholder="Optional"
                  />
                </Field>

                {amountMode === "single" ? (
                  <Field id="map-amt-col" label="Amount column">
                    <Input
                      id="map-amt-col"
                      value={mapping.amount_column}
                      onChange={(e) =>
                        updateField("amount_column", e.target.value)
                      }
                      placeholder="Amount"
                    />
                  </Field>
                ) : (
                  <>
                    <Field id="map-debit-col" label="Debit column">
                      <Input
                        id="map-debit-col"
                        value={mapping.debit_column}
                        onChange={(e) =>
                          updateField("debit_column", e.target.value)
                        }
                        placeholder="Debit"
                      />
                    </Field>
                    <Field id="map-credit-col" label="Credit column">
                      <Input
                        id="map-credit-col"
                        value={mapping.credit_column}
                        onChange={(e) =>
                          updateField("credit_column", e.target.value)
                        }
                        placeholder="Credit"
                      />
                    </Field>
                  </>
                )}

                <Field id="map-bal-col" label="Balance column">
                  <Input
                    id="map-bal-col"
                    value={mapping.balance_column}
                    onChange={(e) =>
                      updateField("balance_column", e.target.value)
                    }
                    placeholder="Optional"
                  />
                </Field>
                <Field id="map-dec-sep" label="Decimal separator">
                  <Select
                    id="map-dec-sep"
                    value={mapping.decimal_separator}
                    onChange={(e) =>
                      updateField(
                        "decimal_separator",
                        e.target.value as "." | ",",
                      )
                    }
                  >
                    <option value=".">Dot (.)</option>
                    <option value=",">Comma (,)</option>
                  </Select>
                </Field>
                <Field id="map-thou-sep" label="Thousands separator">
                  <Select
                    id="map-thou-sep"
                    value={mapping.thousands_separator}
                    onChange={(e) =>
                      updateField(
                        "thousands_separator",
                        e.target.value as "" | "," | "." | " ",
                      )
                    }
                  >
                    <option value="">None</option>
                    <option value=",">Comma (,)</option>
                    <option value=".">Dot (.)</option>
                    <option value=" ">Space</option>
                  </Select>
                </Field>
              </div>
            </div>

            <ErrorNotice
              error={
                saveProfileMutation.error ??
                previewMutation.error ??
                confirmMutation.error
              }
            />

            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                variant="outline"
                disabled={saveProfileMutation.isPending}
                onClick={() => saveProfileMutation.mutate()}
              >
                Save profile
              </Button>
              <Button
                type="button"
                variant="outline"
                disabled={!file || previewMutation.isPending}
                onClick={() => previewMutation.mutate()}
              >
                <Upload aria-hidden="true" />
                Preview import
              </Button>
              <Button
                type="button"
                disabled={!canConfirm}
                onClick={() => confirmMutation.mutate()}
              >
                Confirm import
              </Button>
            </div>

            {dryRunResult && (
              <div className="space-y-4 rounded-xl border border-border bg-canvas p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className={cn(
                        "inline-flex rounded-full px-2.5 py-1 text-xs font-semibold",
                        dryRunResult.row_errors.length === 0
                          ? "bg-accent text-accent-foreground"
                          : "bg-danger text-destructive",
                      )}
                    >
                      {dryRunResult.row_errors.length === 0
                        ? "Ready to import"
                        : `${dryRunResult.row_errors.length} row error(s)`}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      Previewing {dryRunResult.preview_lines.length} line(s) ·{" "}
                      {dryRunResult.skipped_duplicates} duplicate(s) skipped
                    </span>
                  </div>
                </div>

                {dryRunResult.warnings.map((w, i) => (
                  <p
                    key={i}
                    className="rounded-md bg-warning px-3 py-2 text-sm text-warning-foreground"
                  >
                    {w}
                  </p>
                ))}

                {dryRunResult.row_errors.length > 0 && (
                  <div
                    role="alert"
                    className="rounded-md bg-danger px-3 py-2.5 text-sm text-destructive"
                  >
                    <ul className="list-disc pl-5">
                      {dryRunResult.row_errors.map((e, i) => (
                        <li key={i}>
                          Row {e.row}: {e.message}
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                {dryRunResult.preview_lines.length > 0 && (
                  <Table
                    columns={[
                      "Line",
                      "Date",
                      "Description",
                      "Reference",
                      { label: "Amount", align: "right" },
                      { label: "Balance", align: "right" },
                    ]}
                  >
                    {dryRunResult.preview_lines.map((line) => (
                      <tr key={line.line_number}>
                        <td className="tabular-nums">{line.line_number}</td>
                        <td>{formatDate(line.txn_date)}</td>
                        <td>{line.description}</td>
                        <td className="text-muted-foreground">
                          {line.reference || "—"}
                        </td>
                        <td className="text-right tabular-nums">
                          {line.amount}
                        </td>
                        <td className="text-right tabular-nums text-muted-foreground">
                          {line.balance_after ?? "—"}
                        </td>
                      </tr>
                    ))}
                  </Table>
                )}
              </div>
            )}
          </Panel>

          <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
            <h2 className="px-5 py-4 text-lg font-semibold">
              Imported statements
            </h2>
            {listQuery.isPending ? (
              <div className="p-6">
                <Loading />
              </div>
            ) : listQuery.isError ? (
              <div className="p-5">
                <ErrorState
                  error={listQuery.error}
                  retry={() => void listQuery.refetch()}
                />
              </div>
            ) : listQuery.data.items.length === 0 ? (
              <p className="border-t border-border p-8 text-center text-sm text-muted-foreground">
                No statements imported yet.
              </p>
            ) : (
              <>
                <Table
                  columns={[
                    "File",
                    "Period",
                    { label: "Lines", align: "right" },
                    { label: "Opening", align: "right" },
                    { label: "Closing", align: "right" },
                    "Actions",
                  ]}
                >
                  {listQuery.data.items.map((st) => (
                    <tr
                      key={st.id}
                      className={cn(
                        "hover:bg-muted/40",
                        selectedStmtId === st.id && "bg-muted/50",
                      )}
                    >
                      <td className="font-semibold">{st.file_name}</td>
                      <td>
                        {formatDate(st.period_from)} –{" "}
                        {formatDate(st.period_to)}
                      </td>
                      <td className="text-right tabular-nums">
                        {st.line_count}
                      </td>
                      <td className="text-right tabular-nums">
                        {st.opening_balance ?? "—"}
                      </td>
                      <td className="text-right tabular-nums">
                        {st.closing_balance ?? "—"}
                      </td>
                      <td>
                        <div className="flex flex-wrap gap-2">
                          <Button
                            size="sm"
                            variant="outline"
                            onClick={() =>
                              setSelectedStmtId(
                                selectedStmtId === st.id ? null : st.id,
                              )
                            }
                          >
                            {selectedStmtId === st.id ? "Hide lines" : "View"}
                          </Button>
                          <Button
                            size="sm"
                            variant="outline"
                            onClick={() => {
                              deleteMutation.reset();
                              setDeleteTarget(st);
                            }}
                          >
                            <Trash2 aria-hidden="true" />
                            Delete
                          </Button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </Table>
                <Pagination
                  page={page}
                  size={listQuery.data.page_size}
                  length={listQuery.data.items.length}
                  change={setPage}
                />
              </>
            )}
          </section>

          {selectedStmtId && (
            <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
              <div className="flex flex-wrap items-center justify-between gap-2 px-5 py-4">
                <h2 className="text-lg font-semibold">
                  {detailQuery.data
                    ? `Statement lines · ${detailQuery.data.statement.file_name}`
                    : "Statement lines"}
                </h2>
              </div>
              {detailQuery.isPending ? (
                <div className="p-6">
                  <Loading />
                </div>
              ) : detailQuery.isError ? (
                <div className="p-5">
                  <ErrorState
                    error={detailQuery.error}
                    retry={() => void detailQuery.refetch()}
                  />
                </div>
              ) : (
                <Table
                  columns={[
                    "Date",
                    "Description",
                    "Reference",
                    { label: "Amount", align: "right" },
                    "Status",
                    "Actions",
                  ]}
                >
                  {detailQuery.data.items.map((line) => (
                    <tr key={line.id}>
                      <td>{formatDate(line.txn_date)}</td>
                      <td>{line.description}</td>
                      <td className="text-muted-foreground">
                        {line.reference || "—"}
                      </td>
                      <td className="text-right tabular-nums">{line.amount}</td>
                      <td>
                        <span
                          className={cn(
                            "inline-flex rounded-full px-2.5 py-1 text-xs leading-none font-semibold capitalize",
                            line.status === "matched"
                              ? "bg-accent text-accent-foreground"
                              : line.status === "ignored"
                                ? "bg-warning text-warning-foreground"
                                : "bg-muted text-muted-foreground",
                          )}
                        >
                          {line.status}
                        </span>
                      </td>
                      <td>
                        {line.status !== "matched" && (
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={lineStatusMutation.isPending}
                            onClick={() =>
                              lineStatusMutation.mutate({
                                lineId: line.id,
                                status:
                                  line.status === "ignored"
                                    ? "unmatched"
                                    : "ignored",
                              })
                            }
                          >
                            {line.status === "ignored" ? "Unignore" : "Ignore"}
                          </Button>
                        )}
                      </td>
                    </tr>
                  ))}
                </Table>
              )}
            </section>
          )}
        </>
      )}

      {deleteTarget && (
        <Confirm
          title="Delete bank statement"
          description={`Delete "${deleteTarget.file_name}"? Statements with matched lines cannot be deleted.`}
          close={() => setDeleteTarget(null)}
          confirm={() => deleteMutation.mutate(deleteTarget.id)}
          error={deleteMutation.error}
          busy={deleteMutation.isPending}
        />
      )}
    </div>
  );
}
