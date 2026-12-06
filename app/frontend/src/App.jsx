import React, { useCallback, useEffect, useRef, useState } from "react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { api, STATUS, rfcLabel, ago } from "./api.js";
import Landing from "./Landing.jsx";
import ThemeToggle from "./ThemeToggle.jsx";

// Path routes: / (main page), /workspace, /workspace/<id>, /settings. Old hash links (/#/d/<id>) are rewritten once.
function currentPath() {
  const m = location.hash.match(/^#\/(inbox|settings|d\/[\w-]+)$/);
  if (m) history.replaceState({}, "", m[1] === "inbox" ? "/workspace" : m[1] === "settings" ? "/settings" : "/workspace/" + m[1].slice(2));
  return location.pathname;
}

function go(to) {
  history.pushState({}, "", to);
  dispatchEvent(new PopStateEvent("popstate"));
  scrollTo(0, 0);
}

function Link({ to, onClick, ...p }) {
  const click = (e) => {
    onClick?.(e);
    if (e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    go(to);
  };
  return <a href={to} {...p} onClick={click} />;
}

function useRoute() {
  const [path, setPath] = useState(currentPath);
  useEffect(() => {
    const f = () => setPath(currentPath());
    addEventListener("popstate", f);
    return () => removeEventListener("popstate", f);
  }, []);
  return path.replace(/^\/+|\/+$/g, "").split("/");
}

// Reload when the tab regains focus, so a review opened on a phone is current.
function useRefreshOnFocus(load) {
  useEffect(() => {
    const f = () => document.visibilityState === "visible" && load();
    document.addEventListener("visibilitychange", f);
    return () => document.removeEventListener("visibilitychange", f);
  }, [load]);
}

const Badge = ({ status, children }) => <span className={`badge ${status || ""}`}>{children}</span>;

function Md({ text }) {
  // No rehype-raw: HTML in submitted Markdown is not rendered. Unsafe URL schemes are dropped by react-markdown.
  return (
    <div className="md">
      <Markdown remarkPlugins={[remarkGfm]} components={{ a: (p) => <a {...p} target="_blank" rel="noreferrer noopener" /> }}>
        {text}
      </Markdown>
    </div>
  );
}

// Newest first inside each project; projects ordered by their newest item.
function groupByProject(docs) {
  const m = new Map();
  [...docs].sort((x, y) => new Date(y.updated_at) - new Date(x.updated_at)).forEach((d) => m.set(d.project, [...(m.get(d.project) || []), d]));
  return [...m];
}

function Inbox() {
  const [status, setStatus] = useState("submitted");
  const [project, setProject] = useState("");
  const [projects, setProjects] = useState([]);
  const [docs, setDocs] = useState(null);
  const [err, setErr] = useState("");
  const load = useCallback(() => {
    const q = new URLSearchParams();
    if (status) q.set("status", status);
    if (project) q.set("project", project);
    api(`/api/ui/documents?${q}`).then(setDocs).catch((e) => setErr(e.message));
  }, [status, project]);
  useEffect(load, [load]);
  useRefreshOnFocus(load);
  useEffect(() => { api("/api/ui/projects").then(setProjects).catch(() => {}); }, []);
  const tabs = [["submitted", "Pending"], ["changes_requested", "Changes requested"], ["approved", "Approved"], ["rejected", "Rejected"], ["", "All"]];
  return (
    <>
      <h1>Workspace</h1>
      <div className="row" style={{ marginBottom: 12 }}>
        <div className="chips grow">
          {tabs.map(([v, l]) => <button key={v} className={`chip ${status === v ? "on" : ""}`} onClick={() => setStatus(v)}>{l}</button>)}
        </div>
        <select value={project} onChange={(e) => setProject(e.target.value)} aria-label="Project">
          <option value="">All projects</option>
          {projects.map((p) => <option key={p}>{p}</option>)}
        </select>
      </div>
      {err && <p className="err">{err}</p>}
      {docs === null && <p className="muted">Loading…</p>}
      {docs?.length === 0 && <p className="muted">Nothing here.</p>}
      {groupByProject(docs || []).map(([p, items]) => (
        <div key={p} className="card">
          <h3 style={{ margin: "0 0 6px" }}>{p} <span className="muted small">{items.length}</span></h3>
          <table className="t">
            <thead><tr><th>Task</th><th>Type</th><th>Updated</th><th>Status</th></tr></thead>
            <tbody>
              {items.map((d) => (
                <tr key={d.id}>
                  <td><Link to={`/workspace/${d.id}`}>{d.task_id}</Link></td>
                  <td>{d.kind === "rfc" ? rfcLabel(d.rfc_no) : d.rfc_no ? `task → ${rfcLabel(d.rfc_no)}` : "task"}</td>
                  <td>{ago(d.updated_at)}</td>
                  <td><Badge status={d.status}>{STATUS[d.status]}</Badge></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ))}
    </>
  );
}

function Copy({ text }) {
  const [ok, setOk] = useState(false);
  return (
    <button className="small" style={{ padding: "0 6px" }} title="Copy" aria-label={`Copy ${text}`}
      onClick={() => navigator.clipboard.writeText(text).then(() => { setOk(true); setTimeout(() => setOk(false), 1200); })}>
      {ok ? "✓" : "⧉"}
    </button>
  );
}

// Title is the first H1 of the submission; the body then omits it. Falls back to the task id.
function splitTitle(md, fallback) {
  const m = md.match(/^\s*#\s+(.+?)\s*(?:\n|$)/);
  return m ? [m[1], md.slice(m[0].length)] : [fallback, md];
}

function Doc({ id }) {
  const [doc, setDoc] = useState(null);
  const [mode, setMode] = useState(null); // null | "comment" | "reject": the text box shows only then
  const [text, setText] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const load = useCallback(() => api(`/api/ui/documents/${id}`).then((d) => { setDoc(d); }).catch((e) => setErr(e.message)), [id]);
  useEffect(() => { load(); }, [load]);
  useRefreshOnFocus(load);
  if (!doc) return err ? <p className="err">{err}</p> : <p className="muted">Loading…</p>;

  const act = async (fn, after) => {
    setBusy(true);
    try { setDoc(await fn()); setErr(""); after?.(); } catch (e) { setErr(e.message); if (e.status === 409) load(); } finally { setBusy(false); }
  };
  const decide = (decision, reason) => act(() => api(`/api/ui/documents/${id}/decision`, { method: "POST", body: { decision, reason, revision: doc.current_revision } }), () => { setText(""); setMode(null); });

  const last = doc.revisions[doc.revisions.length - 1];
  const [title, body] = splitTitle(last.content, doc.task_id);
  return (
    <>
      <p className="small"><Link to="/workspace">← Workspace</Link></p>
      <div style={{ marginBottom: 8 }}><Badge status={doc.status}>{STATUS[doc.status]}</Badge></div>
      <h1 style={{ overflowWrap: "anywhere", marginBottom: 8 }}>{title}</h1>
      <div className="small" style={{ marginBottom: 12, display: "grid", gap: 4 }}>
        <div>Project: {doc.project}</div>
        <div>Task id: {doc.task_id} <Copy text={doc.task_id} /></div>
        {doc.rfc_no && <div>RFC: {rfcLabel(doc.rfc_no)} <Copy text={rfcLabel(doc.rfc_no)} /></div>}
        <div>Submitted by: {last.author} · {ago(last.at)}</div>
      </div>

      <div className="card"><Md text={body} /></div>

      {doc.decisions?.length > 0 && (
        <div className="card">
          <h2>Review history</h2>
          {[...doc.decisions].reverse().map((d, i) => (
            <div key={i} className="comment small">
              <Badge status={d.status}>{d.status === "changes_requested" ? "Comment" : STATUS[d.status]}</Badge> {d.reviewer || "reviewer"} · {ago(d.at)}
              {d.reason && <div style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{d.reason}</div>}
            </div>
          ))}
        </div>
      )}

      <div className="decision-bar">
        <>
            {mode && (
              <textarea autoFocus rows={3} placeholder={mode === "reject" ? "Reason for rejecting (required)" : "Write a comment for the agent"} value={text} onChange={(e) => setText(e.target.value)} aria-label={mode === "reject" ? "Reason for rejecting" : "Comment"} />
            )}
            <div className="row" style={mode ? { marginTop: 8 } : undefined}>
              {mode === "comment" && <button className="warn" disabled={busy || !text.trim()} onClick={() => decide("request_changes", text)}>Send comment</button>}
              {mode === "reject" && <button className="bad" disabled={busy || !text.trim()} onClick={() => decide("reject", text)}>Confirm reject</button>}
              {mode ? (
                <>
                  <button onClick={() => { setMode(null); setText(""); }}>Cancel</button>
                  {mode === "comment" && <span className="small muted">Sent to the agent as changes requested.</span>}
                </>
              ) : (
                <>
                  <button className="ok" disabled={busy} onClick={() => decide("approve", "")}>Approve</button>
                  <button className="bad" disabled={busy} onClick={() => setMode("reject")}>Reject</button>
                  <button className="warn" disabled={busy} onClick={() => setMode("comment")}>Comment</button>
                </>
              )}
            </div>
        </>
        {err && <p className="err" style={{ marginBottom: 0 }}>{err}</p>}
      </div>
    </>
  );
}

function Tokens() {
  const [list, setList] = useState(null);
  const [form, setForm] = useState({ name: "", write: true, project: "", days: 90 });
  const [created, setCreated] = useState(null);
  const [err, setErr] = useState("");
  const load = useCallback(() => api("/api/ui/tokens").then(setList).catch((e) => setErr(e.message)), []);
  useEffect(() => { load(); }, [load]);
  const create = async (e) => {
    e.preventDefault();
    try {
      const r = await api("/api/ui/tokens", { method: "POST", body: { name: form.name, write: form.write, project: form.project, expires_days: Number(form.days) } });
      setCreated(r.token); setErr(""); setForm({ ...form, name: "" }); load();
    } catch (x) { setErr(x.message); }
  };
  const revoke = async (t) => {
    if (!confirm(`Revoke "${t.name}"? Agents using it stop working immediately.`)) return;
    try { await api(`/api/ui/tokens/${t.id}`, { method: "DELETE" }); load(); } catch (x) { setErr(x.message); }
  };
  const fmt = (v) => (v ? new Date(v).toLocaleDateString() : "—");
  return (
    <>
      <h2 style={{ fontSize: 18 }}>API tokens</h2>
      <form className="card" onSubmit={create}>
        <h2>New token</h2>
        <div className="row">
          <input placeholder="Name (for example agent-laptop)" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} className="grow" required maxLength={80} />
          <input placeholder="Project (blank = all)" value={form.project} onChange={(e) => setForm({ ...form, project: e.target.value })} />
          <select value={form.days} onChange={(e) => setForm({ ...form, days: e.target.value })} aria-label="Expiry">
            <option value={30}>30 days</option><option value={90}>90 days</option><option value={365}>1 year</option><option value={0}>No expiry</option>
          </select>
          <label><input type="checkbox" checked={form.write} onChange={(e) => setForm({ ...form, write: e.target.checked })} /> Write</label>
          <button className="primary">Create</button>
        </div>
        {err && <p className="err">{err}</p>}
        <p className="small muted">A token can read, and optionally submit. It can never approve or reject.</p>
      </form>
      {created && (
        <div className="card">
          <h2>Copy this token now. It is shown once.</h2>
          <div className="token">{created}</div>
          <p className="small muted">Set it for the agent:</p>
          <div className="token">export WREVIEW_URL={location.origin}<br />export WREVIEW_TOKEN={created}</div>
          <div className="row" style={{ marginTop: 8 }}>
            <button onClick={() => navigator.clipboard?.writeText(created)}>Copy token</button>
            <button onClick={() => setCreated(null)}>Done</button>
          </div>
        </div>
      )}
      <div className="card">
        <table className="t">
          <thead><tr><th>Name</th><th>Access</th><th>Project</th><th>Expires</th><th>Last used</th><th /></tr></thead>
          <tbody>
            {list?.map((t) => (
              <tr key={t.id} style={t.revoked_at ? { opacity: 0.5 } : null}>
                <td>{t.name}</td><td>{t.write ? "read + write" : "read"}</td><td>{t.project || "all"}</td>
                <td>{fmt(t.expires_at)}</td><td>{fmt(t.last_used_at)}</td>
                <td>{t.revoked_at ? "revoked" : <button onClick={() => revoke(t)}>Revoke</button>}</td>
              </tr>
            ))}
            {list?.length === 0 && <tr><td colSpan={6} className="muted">No tokens yet.</td></tr>}
          </tbody>
        </table>
      </div>
    </>
  );
}

function UserMenu({ me, onSignOut }) {
  const [open, setOpen] = useState(false);
  const ref = useRef(null);
  useEffect(() => {
    if (!open) return;
    const close = (e) => { if (e.type === "keydown" ? e.key === "Escape" : !ref.current?.contains(e.target)) setOpen(false); };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", close);
    return () => { document.removeEventListener("mousedown", close); document.removeEventListener("keydown", close); };
  }, [open]);
  return (
    <div className="menu" ref={ref}>
      <button onClick={() => setOpen(!open)} aria-haspopup="menu" aria-expanded={open}>{me.name} ▾</button>
      {open && (
        <div className="menu-list" role="menu">
          <Link to="/settings" role="menuitem" onClick={() => setOpen(false)}>Settings</Link>
          <button role="menuitem" onClick={onSignOut}>Sign out</button>
        </div>
      )}
    </div>
  );
}

export default function App() {
  const [me, setMe] = useState(undefined);
  const [devLogin, setDevLogin] = useState(false);
  const route = useRoute();
  useEffect(() => {
    api("/api/ui/me").then(setMe).catch((e) => { setDevLogin(!!e.data?.dev_login); setMe(null); });
  }, []);
  if (me === undefined) return null;
  // "/" is the main page for everyone. The app lives at /workspace, /workspace/<id> and /settings.
  const inApp = ["workspace", "settings"].includes(route[0]);
  if (me === null || !inApp) return <Landing me={me} devLogin={devLogin} />;
  const signOut = async () => { const r = await api("/auth/logout", { method: "POST" }); location.href = r.redirect; };
  return (
    <>
      <header className="bar">
        <Link to="/workspace" className="brand">wreview</Link>
        <span className="grow" />
        <ThemeToggle />
        <UserMenu me={me} onSignOut={signOut} />
      </header>
      <main>
        {route[0] === "workspace" && route[1] ? <Doc id={route[1]} key={route[1]} /> : route[0] === "settings" ? <><h1>Settings</h1><Tokens /></> : <Inbox />}
      </main>
    </>
  );
}
