"use client";

import { createContext, useContext, useEffect, useState, useRef, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { store } from "@/store";
import { baseApi } from "@/store/api/baseApi";
import { usePathname } from "next/navigation";
import { api, apiRequest } from "@/lib/api";
import { type Dashboard, WORKSPACE_KEY } from "@/lib/workspace";
import { LivePresence } from "./LivePresence";

const Context = createContext<{ dashboard: Dashboard | null; choose: () => void }>({ dashboard: null, choose: () => {} });
export const useWorkspace = () => useContext(Context);
const protectedRoutes = new Set(["dashboard", "videos", "clips", "editor", "analytics", "discover", "swipe", "settings"]);

export function WorkspaceProvider({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const queryClient = useQueryClient();
  const dialogRef = useRef<HTMLElement>(null);
  const protectedPage = protectedRoutes.has(pathname.split("/")[1]);
  const [dashboards, setDashboards] = useState<Dashboard[]>([]);
  const [dashboard, setDashboard] = useState<Dashboard | null>(null);
  const [ready, setReady] = useState(false);
  const [choosing, setChoosing] = useState(false);
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    // Reset the authentication gate when leaving protected routes.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (!protectedPage) { setReady(false); return; }
    let cancelled = false;
    async function boot() {
      await queryClient.cancelQueries();
      if (cancelled) return;
      queryClient.clear(); store.dispatch(baseApi.util.resetApiState());
      setError("");
      const url = new URL(window.location.href);
      const incoming = url.searchParams.get("token");
      if (incoming) {
        localStorage.setItem("shortsyou_jwt", incoming);
        localStorage.removeItem("shortsyou_user");
        sessionStorage.removeItem(WORKSPACE_KEY);
        url.searchParams.delete("token");
        window.history.replaceState(null, "", url.pathname + url.search);
      }
      const token = localStorage.getItem("shortsyou_jwt");
      if (!token) { window.location.replace("/login"); return; }
      try {
        const [user, list] = await Promise.all([api.me(token), apiRequest<Dashboard[]>("/api/v1/workspaces", { token })]);
        if (cancelled) return;
        localStorage.setItem("shortsyou_user", JSON.stringify(user));
        const sameActor = sessionStorage.getItem("shortsyou_workspace_actor") === user.id;
        const saved = sameActor ? sessionStorage.getItem(WORKSPACE_KEY) : null;
        sessionStorage.setItem("shortsyou_workspace_actor", user.id);
        const active = list.find(d => d.id === saved);
        setDashboards(list);
        if (active || list.length === 1) {
          const next = active || list[0];
          sessionStorage.setItem(WORKSPACE_KEY, next.id);
          setDashboard(next); setChoosing(false); setReady(true);
        } else {
          sessionStorage.removeItem(WORKSPACE_KEY);
          setDashboard(null); setChoosing(true);
        }
      } catch (e) { if (!cancelled) setError(e instanceof Error ? e.message : "Unable to load dashboards"); }
    }
    void boot();
    return () => { cancelled = true; };
  }, [protectedPage, attempt, queryClient]);

  useEffect(() => {
    const sync = (event: StorageEvent) => {
      if (event.key === "shortsyou_jwt") window.location.reload();
    };
    const denied = () => { sessionStorage.removeItem(WORKSPACE_KEY); window.location.reload(); };
    window.addEventListener("shortsyou_workspace_denied", denied);
    window.addEventListener("storage", sync);
    return () => { window.removeEventListener("storage", sync); window.removeEventListener("shortsyou_workspace_denied", denied); };
  }, []);

  useEffect(() => {
    if (!protectedPage || (ready && !choosing && !error)) return;
    const previous = document.activeElement as HTMLElement | null;
    const dialog = dialogRef.current;
    dialog?.querySelector<HTMLElement>("button, a")?.focus();
    const trap = (event: KeyboardEvent) => {
      if (event.key === "Escape" && ready) { setChoosing(false); return; }
      if (event.key !== "Tab" || !dialog) return;
      const items = [...dialog.querySelectorAll<HTMLElement>("button:not(:disabled), a[href]")];
      const first = items[0], last = items[items.length - 1];
      if (!first) { event.preventDefault(); return; }
      if (event.shiftKey && (document.activeElement === first || !dialog.contains(document.activeElement))) { event.preventDefault(); last.focus(); }
      else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
    };
    document.addEventListener("keydown", trap);
    return () => { document.removeEventListener("keydown", trap); previous?.focus(); };
  }, [protectedPage, ready, choosing, error, dashboards]);

  function select(next: Dashboard) {
    sessionStorage.setItem(WORKSPACE_KEY, next.id);
    // A document navigation discards both query caches, editor state and in-flight
    // requests together. No old-workspace response can populate the new screen.
    // Full navigation is intentional: workspace caches must not survive the switch.
    // eslint-disable-next-line @next/next/no-location-assign-relative-destination
    window.location.assign("/dashboard");
  }
  function choose() {
    setChoosing(true);
    const token = localStorage.getItem("shortsyou_jwt") || "";
    void apiRequest<Dashboard[]>("/api/v1/workspaces", { token }).then(setDashboards).catch(() => {});
  }

  if (!protectedPage) return children;
  return <Context.Provider value={{ dashboard, choose }}>
    {ready && dashboard && children}
    {ready && dashboard && <LivePresence workspace={dashboard.id} />}
    {(!ready || choosing || error) && <div className="fixed inset-0 z-[10000000] grid place-items-center bg-slate-950/40 p-4 backdrop-blur-sm">
      <section ref={dialogRef} role="dialog" aria-modal="true" aria-labelledby="dashboard-title" className="w-full max-w-md rounded-3xl border border-slate-200 bg-white p-7 shadow-2xl">
        <p className="mb-2 text-xs font-semibold uppercase tracking-widest text-indigo-600">Your workspaces</p>
        <h1 id="dashboard-title" className="text-2xl font-semibold text-slate-900">Choose a dashboard</h1>
        <p className="mt-2 text-sm text-slate-500">Your personal work and team work stay separate.</p>
        {error ? <div role="alert" className="mt-5 text-sm text-rose-700">{error}<button className="ml-3 underline" onClick={() => setAttempt(a => a + 1)}>Try again</button><a className="ml-3 underline" href="/login">Sign in</a></div> : dashboards.length ? <div className="mt-6 grid gap-3">{dashboards.map(d => <button autoFocus={d.id === dashboard?.id || (!dashboard && d === dashboards[0])} key={d.id} onClick={() => select(d)} className="flex items-center justify-between rounded-xl border border-slate-200 px-4 py-4 text-left text-slate-900 transition hover:border-indigo-400 hover:bg-indigo-50 focus-visible:outline-2 focus-visible:outline-indigo-600"><span className="font-medium">{d.name}</span><span className="text-xs capitalize text-slate-500">{d.role}</span></button>)}</div> : <p className="mt-6 text-sm text-slate-500" role="status">Loading dashboards…</p>}
        {ready && <button className="mt-5 text-sm text-slate-600 underline" onClick={() => setChoosing(false)}>Keep working here</button>}
      </section>
    </div>}
  </Context.Provider>;
}

export function WorkspaceBar() {
  const { dashboard, choose } = useWorkspace();
  if (!dashboard) return null;
  return <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200/70 px-5 py-2 text-xs text-slate-600">
    <button onClick={choose} className="rounded-lg px-2 py-1 font-semibold text-slate-800 hover:bg-slate-100" aria-label="Switch dashboard">{dashboard.name} <span aria-hidden="true">⌄</span></button>
    <span>{dashboard.role === "viewer" ? "Viewer · read-only access" : dashboard.role === "editor" ? "Editor · shared team workspace" : "Owner"}</span>
  </div>;
}
