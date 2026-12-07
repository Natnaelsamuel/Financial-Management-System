"use client";

import { useState, type ReactNode } from "react";
import {
  MutationCache,
  QueryCache,
  QueryClient,
  QueryClientProvider,
} from "@tanstack/react-query";
import { ThemeProvider, useTheme } from "next-themes";
import { Toaster, toast } from "sonner";
import { ApiError } from "@/lib/api";
import { errorMessage, requestReference } from "@/lib/i18n";

function notifyError(error: Error) {
  const issue = error instanceof ApiError ? error : undefined;
  const message = errorMessage(issue?.code ?? "unexpected");
  toast.error(message, {
    id: issue?.code ?? "unexpected",
    description: issue?.requestId
      ? requestReference(issue.requestId)
      : undefined,
  });
}

function Notifications() {
  const { resolvedTheme } = useTheme();
  return (
    <Toaster
      position="top-right"
      theme={resolvedTheme === "dark" ? "dark" : "light"}
      richColors
    />
  );
}

export function Providers({ children }: { children: ReactNode }) {
  const [client] = useState(
    () =>
      new QueryClient({
        defaultOptions: { queries: { staleTime: 30_000, retry: false } },
        mutationCache: new MutationCache({
          onError: (error, _variables, _result, mutation) => {
            if (!mutation.meta?.inlineError) notifyError(error);
          },
        }),
        queryCache: new QueryCache({
          onError: (error) => {
            if (!(error instanceof ApiError && error.status === 401))
              notifyError(error);
          },
        }),
      }),
  );
  return (
    <ThemeProvider
      attribute="class"
      defaultTheme="system"
      enableSystem
      disableTransitionOnChange
    >
      <QueryClientProvider client={client}>
        {children}
        <Notifications />
      </QueryClientProvider>
    </ThemeProvider>
  );
}
