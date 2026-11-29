"use client";
import { useEffect, useRef, useState } from "react";
import { usePathname } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { API_URL } from "@/lib/api";
import { store } from "@/store";
import { baseApi } from "@/store/api/baseApi";

type Cursor = { type: string; session: string; userId: string; name: string; page: string; x: number; y: number; visible: boolean };
type Remote = { event: Cursor; node: HTMLDivElement; seen: number };
const colors = ["#7c3aed", "#0284c7", "#059669", "#db2777", "#ea580c"];

export function LivePresence({ workspace }: { workspace: string }) {
  const pathname = usePathname();
  const layer = useRef<HTMLDivElement>(null);
  const queryClient = useQueryClient();
  const [status, setStatus] = useState("Connecting…");
  const [people, setPeople] = useState<string[]>([]);
  useEffect(() => {
    // Account settings are private; presence only follows content pages.
    if (pathname === "/settings") return;
    let stopped = false;
    let socket: WebSocket | null = null;
    let reconnect: ReturnType<typeof setTimeout> | undefined;
    let refresh: ReturnType<typeof setTimeout> | undefined;
    let frame = 0;
    let backoff = 1000;
    let ownSession = "";
    let lastSend = 0;
    let latest = { clientX: 0, clientY: 0, visible: false };
    const remotes = new Map<string, Remote>();
    const page = () => window.location.pathname + window.location.search;
    const surface = () => document.querySelector<HTMLElement>(".workspace-content") || document.querySelector<HTMLElement>("main");
    function roster() {
      setPeople([...new Set([...remotes.values()].map(({ event }) => {
        const section = event.page.split("/")[1]?.split("?")[0] || "dashboard";
        return event.page === page() ? event.name : `${event.name} (${section})`;
      }))]);
    }
    function draw() {
      frame = 0;
      const rect = surface()?.getBoundingClientRect();
      for (const r of remotes.values()) {
        const visible = rect && r.event.visible && r.event.page === page() && Date.now() - r.seen < 12000;
        r.node.style.opacity = visible ? "1" : "0";
        if (visible && rect) r.node.style.transform = `translate3d(${rect.left + r.event.x * rect.width}px,${rect.top + r.event.y * rect.height}px,0)`;
      }
    }
    function scheduleDraw() { if (!frame) frame = requestAnimationFrame(draw); }
    function clear() { for (const r of remotes.values()) r.node.remove(); remotes.clear(); roster(); }
    function receive(event: MessageEvent) {
      let e: Cursor;
      try { e = JSON.parse(event.data); } catch { return; }
      if (e.type === "access_lost") { window.dispatchEvent(new Event("shortsyou_workspace_denied")); return; }
      if (e.type === "ready") { ownSession = e.session; backoff = 1000; setStatus("Live"); send(true); return; }
      if (e.type === "heartbeat") { send(true); return; }
      if (e.type === "changed") {
        // Refresh lists, but never replace an editor's unsaved draft.
        if (pathname.startsWith("/editor")) return;
        if (!refresh) refresh = setTimeout(() => {
          refresh = undefined;
          void queryClient.invalidateQueries();
          store.dispatch(baseApi.util.invalidateTags(["Clips", "Videos", "Jobs", "Analytics", "SwipeDeck", "SwipeStats", "DailyReels"]));
        }, 500);
        return;
      }
      if (e.session === ownSession) return;
      if (e.type === "leave") { remotes.get(e.session)?.node.remove(); remotes.delete(e.session); roster(); return; }
      if (e.type !== "cursor" || !e.session || typeof e.name !== "string") return;
      let r = remotes.get(e.session);
      if (!r) {
        if (remotes.size >= 32 || !layer.current) return;
        const node = document.createElement("div");
        const color = colors[[...e.userId].reduce((sum, c) => sum + c.charCodeAt(0), 0) % colors.length];
        node.className = "team-remote-cursor";
        node.style.color = color;
        const arrow = document.createElement("span"); arrow.textContent = "➤"; arrow.className = "team-cursor-arrow";
        const label = document.createElement("span"); label.textContent = e.name; label.className = "team-cursor-label"; label.style.background = color;
        node.append(arrow, label); layer.current.appendChild(node);
        r = { event: e, node, seen: Date.now() }; remotes.set(e.session, r); roster();
      }
      const pageChanged = r.event.page !== e.page || r.event.name !== e.name;
      r.event = e; r.seen = Date.now();
      if (pageChanged) roster();
      scheduleDraw();
    }
    function send(force = false) {
      if (!ownSession || socket?.readyState !== WebSocket.OPEN || socket.bufferedAmount > 4096) return;
      const now = performance.now(); if (!force && now - lastSend < 66) return;
      const rect = surface()?.getBoundingClientRect(); if (!rect?.width || !rect.height) return;
      const x = (latest.clientX - rect.left) / rect.width, y = (latest.clientY - rect.top) / rect.height;
      socket.send(JSON.stringify({ type: "cursor", page: page(), x: Math.max(0, Math.min(1, x)), y: Math.max(0, Math.min(1, y)), visible: latest.visible && !document.hidden && x >= 0 && x <= 1 && y >= 0 && y <= 1 }));
      lastSend = now;
    }
    function connect() {
      if (stopped || document.hidden) return;
      const token = localStorage.getItem("shortsyou_jwt"); if (!token) return;
      ownSession = "";
      const url = new URL("/api/v1/presence", API_URL); url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
      try { socket = new WebSocket(url); } catch { setStatus("Presence unavailable"); return; }
      socket.onopen = () => socket?.send(JSON.stringify({ token, workspace }));
      socket.onmessage = receive;
      socket.onerror = () => socket?.close();
      socket.onclose = () => {
        ownSession = ""; clear(); if (stopped) return;
        setStatus("Reconnecting…");
        reconnect = setTimeout(connect, backoff + Math.random() * 500); backoff = Math.min(backoff * 2, 30000);
      };
    }
    function move(e: PointerEvent) { latest = { clientX: e.clientX, clientY: e.clientY, visible: true }; send(); }
    function leave() { latest.visible = false; send(true); }
    function scroll() { send(); scheduleDraw(); }
    function visibility() {
      if (document.hidden) { leave(); clearTimeout(reconnect); socket?.close(); }
      else { clearTimeout(reconnect); if (!socket || socket.readyState === WebSocket.CLOSED) connect(); }
    }
    window.addEventListener("pointermove", move, { passive: true });
    document.addEventListener("mouseleave", leave);
    document.addEventListener("scroll", scroll, { passive: true, capture: true });
    document.addEventListener("visibilitychange", visibility);
    window.addEventListener("resize", scheduleDraw);
    const cleanup = setInterval(() => {
      let changed = false;
      for (const [id, r] of remotes) if (Date.now() - r.seen > 12000) { r.node.remove(); remotes.delete(id); changed = true; }
      if (changed) roster();
    }, 3000);
    connect();
    return () => {
      stopped = true; clearTimeout(reconnect); clearTimeout(refresh); clearInterval(cleanup); cancelAnimationFrame(frame);
      socket?.close(); for (const r of remotes.values()) r.node.remove();
      window.removeEventListener("pointermove", move); document.removeEventListener("mouseleave", leave);
      document.removeEventListener("scroll", scroll, true); document.removeEventListener("visibilitychange", visibility);
      window.removeEventListener("resize", scheduleDraw);
    };
  }, [workspace, pathname, queryClient]);
  if (pathname === "/settings") return null;
  return <>
    <div ref={layer} aria-hidden="true" className="pointer-events-none fixed inset-0 z-[9999998] overflow-hidden" />
    <div className="fixed bottom-4 right-4 z-40 max-w-[min(90vw,360px)] rounded-xl border border-slate-200 bg-white/95 px-3 py-2 text-xs text-slate-600 shadow-sm" title="Live team presence">
      <span className={`mr-2 inline-block h-2 w-2 rounded-full ${status === "Live" ? "bg-emerald-500" : "bg-amber-400"}`} />
      {status}{people.length > 0 ? ` · ${people.slice(0, 3).join(", ")}${people.length > 3 ? ` +${people.length - 3}` : ""}` : " · Just you here"}
    </div>
  </>;
}
