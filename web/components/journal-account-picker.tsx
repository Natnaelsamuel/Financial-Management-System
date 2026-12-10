"use client";

import { useEffect, useRef, useState, type Ref } from "react";
import { accountLabel } from "@/components/accounting-ui";
import { Input } from "@/components/ui/input";
import type { Account } from "@/lib/api";
import { cn } from "@/lib/utils";

export function JournalAccountPicker({
  id,
  label,
  error,
  accounts,
  value,
  change,
  blur,
  inputRef,
}: {
  id: string;
  label: string;
  error?: string;
  accounts: Account[];
  value: string;
  change: (value: string) => void;
  blur: () => void;
  inputRef: Ref<HTMLInputElement>;
}) {
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const [index, setIndex] = useState(-1);
  const list = useRef<HTMLUListElement>(null);
  const selected = accounts.find((account) => account.id === value);
  const filter = search.trim().toLowerCase();
  const matches = open
    ? accounts
        .filter(
          (account) =>
            account.is_active &&
            account.is_postable &&
            (account.code.toLowerCase().includes(filter) ||
              account.name.toLowerCase().includes(filter)),
        )
        .slice(0, 30)
    : [];
  const active = matches[index];
  const listId = `${id}-options`;

  useEffect(() => {
    if (active)
      list.current
        ?.querySelector('[aria-selected="true"]')
        ?.scrollIntoView({ block: "nearest" });
  }, [active]);

  function close() {
    setOpen(false);
    setSearch("");
    setIndex(-1);
  }

  function select(account: Account) {
    change(account.id);
    close();
  }

  return (
    <div className="relative">
      <Input
        id={id}
        ref={inputRef}
        role="combobox"
        aria-label={label}
        aria-expanded={open}
        aria-autocomplete="list"
        aria-controls={open ? listId : undefined}
        aria-activedescendant={active ? `${listId}-${active.id}` : undefined}
        aria-invalid={!!error}
        aria-describedby={error ? `${id}-error` : undefined}
        className="h-10"
        autoComplete="off"
        placeholder="Search code or name"
        value={selected ? accountLabel(selected) : search}
        onFocus={(event) => {
          event.currentTarget.select();
          setOpen(true);
        }}
        onClick={() => setOpen(true)}
        onBlur={() => {
          close();
          blur();
        }}
        onChange={(event) => {
          if (value) change("");
          setSearch(event.target.value);
          setIndex(-1);
          setOpen(true);
        }}
        onKeyDown={(event) => {
          if (event.key === "ArrowDown" || event.key === "ArrowUp") {
            event.preventDefault();
            setOpen(true);
            if (!open) setIndex(0);
            else if (event.key === "ArrowDown")
              setIndex(Math.min(index + 1, matches.length - 1));
            else setIndex(Math.max(index - 1, 0));
          } else if (event.key === "Enter") {
            event.preventDefault();
            if (active) select(active);
          } else if (event.key === "Escape" && open) {
            event.preventDefault();
            close();
          }
        }}
      />
      {open && (
        <ul
          ref={list}
          id={listId}
          role="listbox"
          aria-label={label}
          className="absolute z-20 mt-1 max-h-56 w-full min-w-44 overflow-auto rounded-md border border-border bg-card p-1 shadow-lg"
        >
          {matches.length ? (
            matches.map((account) => (
              <li key={account.id} role="presentation">
                <button
                  id={`${listId}-${account.id}`}
                  type="button"
                  role="option"
                  tabIndex={-1}
                  aria-selected={active?.id === account.id}
                  className={cn(
                    "w-full rounded px-2.5 py-2 text-left text-sm hover:bg-muted",
                    active?.id === account.id &&
                      "bg-accent text-accent-foreground",
                  )}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => select(account)}
                >
                  {accountLabel(account)}
                </button>
              </li>
            ))
          ) : (
            <li
              role="presentation"
              className="p-2 text-sm text-muted-foreground"
            >
              No active postable accounts match.
            </li>
          )}
        </ul>
      )}
    </div>
  );
}
