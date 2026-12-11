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
import { errorMessage } from "@/lib/i18n";

function notifyError(error: Error) {
  const message = errorMessage(error);
  toast.error(message, { id: message });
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
          onError: (error, query) => {
            if (query.meta?.inlineError) return;
            if (error instanceof ApiError && error.status === 401) return;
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
