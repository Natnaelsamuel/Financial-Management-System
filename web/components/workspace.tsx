"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  createContext,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeftRight,
  BookOpen,
  Building2,
  CalendarRange,
  ChevronDown,
  ClipboardList,
  FileInput,
  FileText,
  Landmark,
  LayoutDashboard,
  Layers,
  Link2,
  LogOut,
  Menu,
  NotebookPen,
  Percent,
  Plus,
  Scale,
  Settings,
  Users,
  UsersRound,
  X,
} from "lucide-react";
import { Brand, Loading, ThemeToggle } from "@/components/chrome";
import { Button } from "@/components/ui/button";
import {
  api,
  ApiError,
  type Company,
  type Membership,
  type Role,
  type User,
} from "@/lib/api";
import { errorMessage, text } from "@/lib/i18n";
import { routes } from "@/lib/routes";
import { announceSessionChange, sessionEventKey } from "@/lib/session-events";
import { cn } from "@/lib/utils";

type WorkspaceData = {
  user: User;
  company: Company | null;
  memberships: Membership[];
  role?: Role;
};
type WorkspaceState = WorkspaceData & {
  selectCompany: (id: string) => void;
  switching: boolean;
  checkStatus: () => void;
  checking: boolean;
};

const workspaceKey = ["workspace"] as const;
const WorkspaceContext = createContext<WorkspaceState | null>(null);

export function useWorkspace() {
  const result = useContext(WorkspaceContext);
  if (!result) throw new Error("Workspace provider is missing");
  return result;
}

export function companyBlocked(company: Company | null) {
  return company && company.status !== "trial" && company.status !== "active";
}

async function loadWorkspace(signal: AbortSignal): Promise<WorkspaceData> {
  const user = await api.me(signal);
  if (user.is_platform_admin) return { user, company: null, memberships: [] };
  const [memberships, company] = await Promise.all([
    api.memberships(signal),
    api.currentCompany(signal),
  ]);
  const membership = memberships.find((item) => item.id === company?.id);
  return {
    user,
    memberships,
    company: membership ? company : null,
    role: membership?.role,
  };
}

function workspaceRedirect(path: string, data: WorkspaceData) {
  if (data.user.is_platform_admin)
    return path.startsWith("/platform/") ? null : routes.platformCompanies;
  if (path.startsWith("/platform/")) return routes.dashboard;
  if (path === routes.register) return null;
  if (companyBlocked(data.company))
    return path === routes.approval ? null : routes.approval;
  if (!data.company && path !== routes.dashboard) return routes.dashboard;
  if (path === routes.approval)
    return data.role === "admin" ? routes.setup : routes.dashboard;
  if (
    (path === routes.team ||
      path === routes.settings ||
      path === routes.openingBalances ||
      path === routes.customerOpeningBalances ||
      path === routes.vendorOpeningBalances ||
      path.startsWith("/settings/") ||
      path.endsWith("/reconciliation-setup") ||
      path === routes.setup) &&
    data.role !== "admin"
  )
    return routes.dashboard;
  return null;
}

const overview = {
  href: routes.dashboard,
  label: text.nav.overview,
  icon: LayoutDashboard,
};
const register = {
  href: routes.register,
  label: text.nav.register,
  icon: Plus,
};
const application = {
  href: routes.approval,
  label: text.nav.status,
  icon: ClipboardList,
};
type NavIcon = typeof BookOpen;
type NavItem = { href: string; label: string; icon: NavIcon };
type NavGroup = { label: string; items: NavItem[] };

const bookItems: NavItem[] = [
  { href: routes.accounts, label: text.nav.accounts, icon: BookOpen },
  {
    href: routes.fiscalYears,
    label: text.nav.fiscalYears,
    icon: CalendarRange,
  },
  {
    href: routes.journalEntries,
    label: text.nav.journalEntries,
    icon: NotebookPen,
  },
  { href: routes.journalBatches, label: text.nav.journalBatches, icon: Layers },
];
const salesItems: NavItem[] = [
  { href: routes.customers, label: text.nav.customers, icon: UsersRound },
  {
    href: routes.salesInvoices,
    label: text.nav.salesInvoices,
    icon: FileText,
  },
  { href: routes.receipts, label: text.nav.receipts, icon: FileInput },
  { href: routes.creditNotes, label: text.nav.creditNotes, icon: NotebookPen },
];
const payablesItems: NavItem[] = [
  { href: routes.vendors, label: text.nav.vendors, icon: Building2 },
  {
    href: routes.purchaseBills,
    label: text.nav.purchaseBills,
    icon: FileText,
  },
  {
    href: routes.vendorPayments,
    label: text.nav.vendorPayments,
    icon: FileInput,
  },
  { href: routes.debitNotes, label: text.nav.debitNotes, icon: NotebookPen },
  { href: routes.refunds, label: text.nav.refunds, icon: FileInput },
];
const bankingItems: NavItem[] = [
  { href: routes.bankAccounts, label: text.nav.bankAccounts, icon: Landmark },
  {
    href: routes.bankTransactions,
    label: text.nav.bankTransactions,
    icon: ArrowLeftRight,
  },
];
const reportItems: NavItem[] = [
  { href: routes.trialBalance, label: text.nav.trialBalance, icon: Scale },
  {
    href: routes.receivablesAging,
    label: text.nav.receivablesAging,
    icon: CalendarRange,
  },
  {
    href: routes.receivablesReconciliation,
    label: text.nav.receivablesReconciliation,
    icon: Scale,
  },
  {
    href: routes.payablesAging,
    label: text.nav.payablesAging,
    icon: CalendarRange,
  },
  {
    href: routes.payablesReconciliation,
    label: text.nav.payablesReconciliation,
    icon: Scale,
  },
  {
    href: routes.outstandingItems,
    label: text.nav.outstandingItems,
    icon: CalendarRange,
  },
  {
    href: routes.cashPosition,
    label: text.nav.cashPosition,
    icon: Landmark,
  },
  { href: routes.audit, label: text.nav.audit, icon: ClipboardList },
];
const administrationItems: NavItem[] = [
  {
    href: routes.openingBalances,
    label: text.nav.openingBalances,
    icon: FileInput,
  },
  {
    href: routes.customerOpeningBalances,
    label: text.nav.customerOpeningBalances,
    icon: FileInput,
  },
  {
    href: routes.vendorOpeningBalances,
    label: text.nav.vendorOpeningBalances,
    icon: FileInput,
  },
  { href: routes.taxRates, label: text.nav.taxRates, icon: Percent },
  {
    href: routes.accountMappings,
    label: text.nav.accountMappings,
    icon: Link2,
  },
  { href: routes.team, label: text.nav.team, icon: Users },
  { href: routes.setup, label: text.features.setup, icon: ClipboardList },
  { href: routes.settings, label: text.nav.settings, icon: Settings },
];

const memberGroups: NavGroup[] = [
  { label: text.nav.groups.books, items: bookItems },
  { label: text.nav.groups.sales, items: salesItems },
  { label: text.nav.groups.payables, items: payablesItems },
  { label: text.nav.groups.banking, items: bankingItems },
  { label: text.nav.groups.reports, items: reportItems },
];
const adminGroups: NavGroup[] = [
  ...memberGroups,
  { label: text.nav.groups.administration, items: administrationItems },
];
const platformNavigation = [
  {
    href: routes.platformCompanies,
    label: text.nav.platformCompanies,
    icon: Building2,
  },
  { href: routes.platformAudit, label: text.nav.audit, icon: ClipboardList },
];

function navigation(data: WorkspaceData) {
  if (data.user.is_platform_admin) return platformNavigation;
  if (companyBlocked(data.company)) return [application, register];
  if (!data.company) return [overview, register];
  return data.role === "admin" ? adminGroups : memberGroups;
}

export function ErrorState({
  error,
  retry,
}: {
  error: Error;
  retry: () => void;
}) {
  return (
    <section
      className="rounded-xl border border-border bg-card p-7"
      role="alert"
    >
      <p className="font-semibold">{text.errors.title}</p>
      <p className="mt-1 text-sm text-muted-foreground">
        {errorMessage(error)}
      </p>
      <Button variant="outline" size="sm" className="mt-4" onClick={retry}>
        {text.retry}
      </Button>
    </section>
  );
}

export function Workspace({ children }: { children: ReactNode }) {
  const path = usePathname();
  const router = useRouter();
  const client = useQueryClient();
  const [drawer, setDrawer] = useState(false);
  const query = useQuery({
    queryKey: workspaceKey,
    queryFn: ({ signal }) => loadWorkspace(signal),
    staleTime: 0,
    refetchInterval: 15_000,
  });
  const select = useMutation({
    mutationFn: api.selectCompany,
    onMutate: async () => {
      await client.cancelQueries({ queryKey: ["tenant"] });
      await client.cancelQueries({ queryKey: workspaceKey });
    },
    onSuccess: async () => {
      client.removeQueries({ queryKey: ["tenant"] });
      announceSessionChange();
      await client.invalidateQueries({ queryKey: workspaceKey });
      const data = client.getQueryData<WorkspaceData>(workspaceKey);
      router.replace(
        companyBlocked(data?.company ?? null)
          ? routes.approval
          : routes.dashboard,
      );
    },
  });
  const logout = useMutation({
    mutationFn: api.logout,
    onSuccess: () => {
      client.clear();
      announceSessionChange();
      window.location.replace(routes.login);
    },
  });
  const next = query.data ? workspaceRedirect(path, query.data) : null;

  useEffect(() => {
    if (
      query.error instanceof ApiError &&
      (query.error.status === 401 || query.error.code === "membership_inactive")
    ) {
      client.clear();
      window.location.replace(routes.login);
      return;
    }
    if (next && !select.isPending) router.replace(next);
  }, [query.error, client, next, router, select.isPending]);

  useEffect(() => {
    void client.invalidateQueries({ queryKey: workspaceKey });
  }, [client, path]);

  useEffect(() => {
    function sync(event: StorageEvent) {
      if (event.key === sessionEventKey) {
        window.location.reload();
      }
    }
    window.addEventListener("storage", sync);
    return () => window.removeEventListener("storage", sync);
  }, []);

  if (query.isPending)
    return (
      <main className="grid min-h-svh place-items-center bg-canvas">
        <Loading />
      </main>
    );
  if (query.isError || !query.data)
    return (
      <main className="mx-auto mt-20 max-w-md px-4">
        <ErrorState
          error={query.error ?? new Error()}
          retry={() => void query.refetch()}
        />
      </main>
    );

  const data = query.data;
  const items = navigation(data);
  const flatItems = items.flatMap((entry) =>
    "items" in entry ? entry.items : [entry],
  );
  const currentItem = flatItems.find(
    (item) => item.href === path || path.startsWith(`${item.href}/`),
  );
  const heading = currentItem?.label ?? text.nav.section;

  function navLink({ href, label, icon: Icon }: NavItem) {
    return (
      <Link
        key={href}
        href={href}
        prefetch={false}
        aria-current={
          path === href
            ? "page"
            : currentItem?.href === href
              ? "location"
              : undefined
        }
        onClick={() => setDrawer(false)}
        className={cn(
          "flex min-h-10 items-center gap-2.5 rounded-lg px-3 text-[13px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring",
          currentItem?.href === href
            ? "bg-accent font-semibold text-accent-foreground"
            : "text-muted-foreground hover:bg-muted hover:text-foreground",
        )}
      >
        <Icon aria-hidden="true" className="size-4 shrink-0" />
        {label}
      </Link>
    );
  }
  const initials = data.user.name
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((word) => word[0])
    .join("")
    .toUpperCase();
  const switchCompany = (id: string) => {
    if (id && id !== data.company?.id) select.mutate(id);
  };

  return (
    <WorkspaceContext.Provider
      value={{
        ...data,
        selectCompany: switchCompany,
        switching: select.isPending,
        checkStatus: () => void query.refetch(),
        checking: query.isFetching,
      }}
    >
      <div className="min-h-svh bg-canvas lg:grid lg:grid-cols-[16.25rem_minmax(0,1fr)]">
        <a
          href="#main-content"
          className="sr-only z-50 focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:rounded-md focus:bg-background focus:p-3"
        >
          {text.nav.skip}
        </a>
        {drawer && (
          <button
            type="button"
            className="fixed inset-0 z-20 bg-black/50 lg:hidden"
            aria-label={text.nav.closeMenu}
            onClick={() => setDrawer(false)}
          />
        )}
        <aside
          id="workspace-menu"
          aria-label={text.nav.menu}
          onKeyDown={(event) => {
            if (event.key === "Escape") setDrawer(false);
          }}
          className={cn(
            "z-30 h-svh w-65 flex-col border-r border-border bg-background p-4.5 lg:sticky lg:top-0 lg:flex lg:w-auto",
            drawer ? "fixed inset-y-0 left-0 flex" : "hidden",
          )}
        >
          <div className="flex h-10 items-center justify-between gap-2 px-1">
            <Brand />
            <Button
              variant="ghost"
              size="icon"
              className="lg:hidden"
              aria-label={text.nav.closeMenu}
              onClick={() => setDrawer(false)}
            >
              <X aria-hidden="true" />
            </Button>
          </div>
          {!data.user.is_platform_admin && data.memberships.length > 0 && (
            <div className="mt-7">
              <label
                htmlFor="company-switcher"
                className="mb-2 block px-1 text-xs font-semibold text-muted-foreground"
              >
                {text.nav.company}
              </label>
              <div className="relative">
                <Building2
                  aria-hidden="true"
                  className="pointer-events-none absolute top-3 left-3 size-4 text-accent-foreground"
                />
                <select
                  id="company-switcher"
                  value={data.company?.id ?? ""}
                  disabled={select.isPending}
                  onChange={(event) => {
                    switchCompany(event.target.value);
                    setDrawer(false);
                  }}
                  className="h-10 w-full appearance-none rounded-lg border border-border bg-canvas pr-8 pl-9 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <option value="" disabled>
                    {text.nav.selectCompany}
                  </option>
                  {data.memberships.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name}
                    </option>
                  ))}
                </select>
                <ChevronDown
                  aria-hidden="true"
                  className="pointer-events-none absolute top-3 right-3 size-4 text-muted-foreground"
                />
              </div>
              {data.company && !companyBlocked(data.company) && (
                <Link
                  href={routes.register}
                  prefetch={false}
                  onClick={() => setDrawer(false)}
                  className="mt-2 flex items-center gap-1.5 px-1 py-1 text-xs font-medium text-primary hover:underline"
                >
                  <Plus aria-hidden="true" className="size-3.5" />
                  {text.nav.register}
                </Link>
              )}
            </div>
          )}
          <nav
            aria-label={text.nav.menu}
            className="mt-7 min-h-0 space-y-1 overflow-y-auto"
          >
            {items.map((entry) =>
              "items" in entry ? (
                <section
                  key={entry.label}
                  aria-label={entry.label}
                  className="pt-4 first:pt-0"
                >
                  <p className="px-3 pb-1.5 text-[11px] font-bold uppercase tracking-wider text-primary">
                    {entry.label}
                  </p>
                  {entry.items.map(navLink)}
                </section>
              ) : (
                navLink(entry)
              ),
            )}
          </nav>
          <div className="mt-auto border-t border-border pt-4">
            <div className="flex min-w-0 items-center gap-2.5 px-1">
              <div
                className="grid size-8 shrink-0 place-items-center rounded-full bg-accent text-xs font-semibold text-accent-foreground"
                aria-hidden="true"
              >
                {initials}
              </div>
              <div className="min-w-0 flex-1">
                <p className="truncate text-sm font-semibold">
                  {data.user.name}
                </p>
                <p className="truncate text-xs text-muted-foreground">
                  {data.user.is_platform_admin
                    ? text.roles.platform_admin
                    : data.role
                      ? text.roles[data.role]
                      : data.user.email}
                </p>
              </div>
              <Button
                variant="ghost"
                size="icon"
                className="size-8"
                disabled={logout.isPending}
                aria-label={text.auth.logout}
                title={text.auth.logout}
                onClick={() => logout.mutate()}
              >
                <LogOut aria-hidden="true" />
              </Button>
            </div>
          </div>
        </aside>
        <div className="min-w-0">
          <header className="flex h-16 items-center justify-between border-b border-border bg-background px-4 sm:px-8">
            <div className="flex min-w-0 items-center gap-2">
              <Button
                variant="ghost"
                size="icon"
                className="-ml-2 lg:hidden"
                aria-controls="workspace-menu"
                aria-expanded={drawer}
                aria-label={text.nav.openMenu}
                onClick={() => setDrawer(true)}
              >
                <Menu aria-hidden="true" />
              </Button>
              <span className="truncate text-sm font-semibold">{heading}</span>
            </div>
            <ThemeToggle />
          </header>
          <main
            id="main-content"
            className="mx-auto max-w-360 p-4 sm:p-8 lg:p-9"
          >
            {next || select.isPending ? <Loading /> : children}
          </main>
        </div>
      </div>
    </WorkspaceContext.Provider>
  );
}
