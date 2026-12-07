import { locale, text } from "./i18n";

export function formatDate(
  value: Date | string,
  { includeTime = false }: { includeTime?: boolean } = {},
) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return text.none;
  // TODO(Ethiopian calendar): convert here when Ethiopian display is in scope.
  return new Intl.DateTimeFormat(locale, {
    calendar: "gregory",
    dateStyle: "medium",
    timeStyle: includeTime ? "short" : undefined,
    timeZone: "UTC",
  }).format(date);
}

export function formatMonth(month: number) {
  return new Intl.DateTimeFormat(locale, {
    month: "long",
    timeZone: "UTC",
    calendar: "gregory",
  }).format(new Date(Date.UTC(2000, month - 1, 1)));
}
