export const sessionEventKey = "financial-management-workspace-change";

export function announceSessionChange() {
  try {
    localStorage.setItem(sessionEventKey, crypto.randomUUID());
  } catch {
    // The current tab can continue when browser storage is unavailable.
  }
}
