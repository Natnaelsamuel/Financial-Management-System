"use client";

import { useId } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm, useWatch } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";
import { ErrorNotice, Field, Panel, Select } from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { api, type Company } from "@/lib/api";

const postingSchema = z.object({
  posting_mode: z.enum(["realtime", "batch"]),
  batch_requires_second_poster: z.boolean(),
});

export function PostingSettingsForm({ company }: { company: Company }) {
  const id = useId();
  const client = useQueryClient();
  const form = useForm<z.infer<typeof postingSchema>>({
    resolver: zodResolver(postingSchema),
    defaultValues: {
      posting_mode: company.posting_mode,
      batch_requires_second_poster: company.batch_requires_second_poster,
    },
  });
  const mode = useWatch({ control: form.control, name: "posting_mode" });
  const mutation = useMutation({
    mutationFn: api.settings,
    onSuccess: async (saved) => {
      form.reset({
        posting_mode: saved.posting_mode,
        batch_requires_second_poster: saved.batch_requires_second_poster,
      });
      await Promise.all([
        client.invalidateQueries({ queryKey: ["workspace"] }),
        client.invalidateQueries({ queryKey: ["tenant", company.id, "audit"] }),
      ]);
      toast.success("Posting settings saved.");
    },
    meta: { inlineError: true },
  });
  return (
    <Panel className="space-y-4">
      <div>
        <h2 className="text-base font-semibold">Journal posting</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          Control whether drafts post immediately or require batch review.
        </p>
      </div>
      <form
        onSubmit={form.handleSubmit((values) => mutation.mutate(values))}
        className="space-y-4"
      >
        <fieldset disabled={mutation.isPending} className="space-y-4">
          <Field id={`${id}-mode`} label="Posting mode">
            <Select
              id={`${id}-mode`}
              className="max-w-sm"
              aria-describedby={`${id}-help`}
              {...form.register("posting_mode")}
            >
              <option value="realtime">Real-time posting</option>
              <option value="batch">Batch posting</option>
            </Select>
            <p id={`${id}-help`} className="text-sm text-muted-foreground">
              Real-time posting lets you post entries individually. Batch
              posting groups drafts for review and posts them together.
            </p>
          </Field>
          {mode === "batch" && (
            <div className="rounded-lg border border-border bg-canvas p-4">
              <label className="flex items-center gap-3 text-sm font-semibold">
                <input
                  type="checkbox"
                  className="size-4 accent-primary"
                  aria-describedby={`${id}-poster-help`}
                  {...form.register("batch_requires_second_poster")}
                />
                Require a different batch poster
              </label>
              <p
                id={`${id}-poster-help`}
                className="mt-1 pl-7 text-sm text-muted-foreground"
              >
                A company member other than the batch creator must post it.
              </p>
            </div>
          )}
        </fieldset>
        <ErrorNotice error={mutation.error} />
        <Button
          type="submit"
          disabled={mutation.isPending || !form.formState.isDirty}
        >
          Save posting settings
        </Button>
      </form>
    </Panel>
  );
}
