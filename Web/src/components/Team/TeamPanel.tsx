"use client";
import { useEffect, useState, type FormEvent } from "react";
import { apiRequest } from "@/lib/api";
import { useWorkspace } from "./WorkspaceProvider";

type Member = { id: string; email: string; role: "editor" | "viewer"; userId?: string };
export function TeamPanel() {
  const { dashboard } = useWorkspace();
  const [members, setMembers] = useState<Member[]>([]);
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("editor");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const token = () => localStorage.getItem("shortsyou_jwt") || "";
  async function load() { setMembers(await apiRequest<Member[]>("/api/v1/team/members", { token: token() })); }
  useEffect(() => {
    if (dashboard?.role !== "owner") return;
    let cancelled = false;
    void apiRequest<Member[]>("/api/v1/team/members", { token: localStorage.getItem("shortsyou_jwt") || "" })
      .then(rows => { if (!cancelled) setMembers(rows); })
      .catch(e => { if (!cancelled) setError(e.message); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [dashboard?.id, dashboard?.role]);
  async function grant(e: FormEvent) {
    e.preventDefault(); setBusy(true); setError(""); setMessage("");
    try {
      await apiRequest("/api/v1/team/members", { token: token(), method: "POST", body: JSON.stringify({ email, role }) });
      setEmail(""); await load(); setMessage("Access granted. Ask your teammate to sign in with this Google email and choose your dashboard.");
    } catch (e) { setError(e instanceof Error ? e.message : "Unable to grant access"); } finally { setBusy(false); }
  }
  async function remove(member: Member) {
    setBusy(true); setError(""); setMessage("");
    try { await apiRequest(`/api/v1/team/members/${encodeURIComponent(member.id)}`, { token: token(), method: "DELETE" }); await load(); setMessage(`Access removed for ${member.email}.`); }
    catch (e) { setError(e instanceof Error ? e.message : "Unable to remove access"); } finally { setBusy(false); }
  }
  if (dashboard?.role !== "owner") return <div className="rounded-2xl border border-slate-200 bg-white p-6 text-sm text-slate-600">Only the dashboard owner can manage this team.</div>;
  return <section className="rounded-2xl border border-slate-200 bg-white p-6 text-slate-900 shadow-sm">
    <h2 className="text-xl font-semibold">Your team</h2>
    <p className="mt-2 max-w-xl text-sm text-slate-500">Give teammates access to your dashboard. Editors can create and manage content. Viewers can browse it. Account connections and team access stay with you.</p>
    <form onSubmit={grant} className="mt-6 flex flex-wrap items-end gap-3">
      <label className="min-w-48 flex-1 text-sm font-medium">Google email<input required type="email" maxLength={254} value={email} onChange={e => setEmail(e.target.value)} placeholder="teammate@gmail.com" className="mt-2 block w-full rounded-xl border border-slate-300 px-3 py-2.5" /></label>
      <label className="text-sm font-medium">Role<select value={role} onChange={e => setRole(e.target.value)} className="mt-2 block rounded-xl border border-slate-300 px-3 py-2.5"><option value="editor">Editor</option><option value="viewer">Viewer</option></select></label>
      <button disabled={busy || loading} className="rounded-xl bg-indigo-600 px-5 py-2.5 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-50">{busy ? "Saving…" : "Give access"}</button>
    </form>
    <p className="mt-3 text-xs text-slate-500">To change a role, enter the same email and choose a new role. Access is available at sign-in; no invitation email is sent.</p>
    {error && <p role="alert" className="mt-4 text-sm text-rose-700">{error}</p>}
    {message && <p role="status" className="mt-4 text-sm text-emerald-700">{message}</p>}
    <ul className="mt-6 divide-y divide-slate-100">{members.map(m => <li key={m.id} className="flex flex-wrap items-center gap-3 py-4"><div className="min-w-0 flex-1"><p className="break-all text-sm font-medium">{m.email}</p><p className="mt-1 text-xs capitalize text-slate-500">{m.role} · {m.userId ? "Joined" : "Waiting for sign-in"}</p></div><button disabled={busy || loading} onClick={() => remove(m)} className="rounded-lg px-3 py-2 text-xs font-semibold text-rose-600 hover:bg-rose-50 disabled:opacity-50" aria-label={`Remove access for ${m.email}`}>Remove access</button></li>)}</ul>
    {loading && <p className="mt-6 text-sm text-slate-500" role="status">Loading team…</p>}
    {!loading && !members.length && !error && <p className="mt-6 text-sm text-slate-500">Your team starts here. Add your first teammate above.</p>}
  </section>;
}
