"use client";

import { useState, type FormEvent } from "react";
import { Mail } from "lucide-react";
import { brand } from "@/config/brand";
import { MkButton } from "./primitives";

export function ContactForm() {
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [company, setCompany] = useState("");
  const [message, setMessage] = useState("");

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const subject = encodeURIComponent(
      `Early access inquiry${company.trim() ? ` — ${company.trim()}` : ""}`,
    );
    const body = encodeURIComponent(
      [
        `Name: ${name.trim()}`,
        `Email: ${email.trim()}`,
        `Company: ${company.trim() || "—"}`,
        "",
        message.trim(),
      ].join("\n"),
    );
    window.location.href = `mailto:${brand.contactEmail}?subject=${subject}&body=${body}`;
  };

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      <div className="grid gap-4 sm:grid-cols-2">
        <div>
          <label
            htmlFor="mk-contact-name"
            className="block text-sm font-medium text-[var(--mk-text)]"
          >
            Your name
          </label>
          <input
            id="mk-contact-name"
            name="name"
            type="text"
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="mk-focus-light mt-1.5 min-h-[44px] w-full rounded-[var(--mk-radius-control)] border border-[var(--mk-border)] bg-[var(--mk-card)] px-3.5 text-sm text-[var(--mk-text)]"
          />
        </div>
        <div>
          <label
            htmlFor="mk-contact-email"
            className="block text-sm font-medium text-[var(--mk-text)]"
          >
            Email address
          </label>
          <input
            id="mk-contact-email"
            name="email"
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className="mk-focus-light mt-1.5 min-h-[44px] w-full rounded-[var(--mk-radius-control)] border border-[var(--mk-border)] bg-[var(--mk-card)] px-3.5 text-sm text-[var(--mk-text)]"
          />
        </div>
      </div>

      <div>
        <label
          htmlFor="mk-contact-company"
          className="block text-sm font-medium text-[var(--mk-text)]"
        >
          Company name
        </label>
        <input
          id="mk-contact-company"
          name="company"
          type="text"
          value={company}
          onChange={(e) => setCompany(e.target.value)}
          className="mk-focus-light mt-1.5 min-h-[44px] w-full rounded-[var(--mk-radius-control)] border border-[var(--mk-border)] bg-[var(--mk-card)] px-3.5 text-sm text-[var(--mk-text)]"
        />
      </div>

      <div>
        <label
          htmlFor="mk-contact-message"
          className="block text-sm font-medium text-[var(--mk-text)]"
        >
          Message
        </label>
        <textarea
          id="mk-contact-message"
          name="message"
          rows={5}
          required
          value={message}
          onChange={(e) => setMessage(e.target.value)}
          className="mk-focus-light mt-1.5 w-full rounded-[var(--mk-radius-control)] border border-[var(--mk-border)] bg-[var(--mk-card)] px-3.5 py-3 text-sm text-[var(--mk-text)]"
        />
      </div>

      <MkButton type="submit" variant="primary" size="lg">
        <Mail className="size-4" aria-hidden="true" />
        Open email draft
      </MkButton>
    </form>
  );
}
