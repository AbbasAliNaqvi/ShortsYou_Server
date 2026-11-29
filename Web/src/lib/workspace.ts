export type Dashboard = { id: string; name: string; role: "owner" | "editor" | "viewer" };
export const WORKSPACE_KEY = "shortsyou_workspace";
export function selectedWorkspace(): string {
  if (typeof window === "undefined") return "";
  return sessionStorage.getItem(WORKSPACE_KEY) || "";
}

export function workspaceStorageKey(key: string): string {
  if (typeof window === "undefined") return key;
  const actor = sessionStorage.getItem("shortsyou_workspace_actor") || "anonymous";
  return `${key}:${actor}:${selectedWorkspace() || actor}`;
}
