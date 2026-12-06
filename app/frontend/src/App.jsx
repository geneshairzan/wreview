import React, { useCallback, useEffect, useRef, useState } from "react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { diffLines } from "diff";
import { api, STATUS, rfcLabel, ago } from "./api.js";

const LOGIN_ERRORS = {
  not_configured: "Sign-in is not configured on the server (SENTRA_URL is missing).",
  state: "Sign-in expired or was tampered with. Try again.",
  denied: "Sign-in was refused by SENTRA.",
  no_access: "Your account has no reviewer access. Ask an admin for the reviewer role in SENTRA.",
  sentra: "Could not reach SENTRA. Try again.",
  server: "Server error during sign-in.",
};

function useRoute() {
  const [hash, setHash] = useState(location.hash);
  useEffect(() => {
    const f = () => setHash(location.hash);
    addEventListener("hashchange", f);
    return () => removeEventListener("hashchange", f);
  }, []);
  return hash.replace(/^#\/?/, "").split("/");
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

function Login({ devLogin }) {
  const code = new URLSearchParams(location.search).get("error");
  const next = encodeURIComponent(location.pathname + location.hash);
  return (
    <div className="center card">
      <h1>wreview</h1>
      <p className="muted">Review tasks, plans and RFCs submitted by agents.</p>
      {code && <p className="err">{LOGIN_ERRORS[code] || "Sign-in failed."}</p>}
      <p><a href={`/auth/start?next=${next}`}><button className="primary">Sign in with SENTRA</button></a></p>
      {devLogin && <p className="small"><a href="/auth/dev">Local dev sign-in</a></p>}
    </div>
  );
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
      <h1>Reviews</h1>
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
      <div className="card list">
        {docs === null && <p className="item muted">Loading…</p>}
        {docs?.length === 0 && <p className="item muted">Nothing here.</p>}
        {docs?.map((d) => (
          <a key={d.id} className="item" href={`#/d/${d.id}`}>
            <div className="row">
              <span className="title grow">{d.project} / {d.task_id}</span>
              <Badge status={d.status}>{STATUS[d.status]}</Badge>
            </div>
            <div className="row small muted">
              <span>{d.kind === "rfc" ? rfcLabel(d.rfc_no) : d.rfc_no ? `task → ${rfcLabel(d.rfc_no)}` : "task"}</span>
              <span>r{d.current_revision}</span>
              <span>{ago(d.updated_at)}</span>
            </div>
          </a>
        ))}
      </div>
    </>
  );
}

function Diff({ from, to }) {
  const parts = diffLines(from, to);
  return (
    <div className="diff card">
      {parts.flatMap((p, i) =>
        p.value.replace(/\n$/, "").split("\n").map((line, j) => (
          <div key={`${i}-${j}`} className={p.added ? "add" : p.removed ? "del" : ""}>{(p.added ? "+ " : p.removed ? "- " : "  ") + line}</div>
        ))
      )}
    </div>
  );
}

function Doc({ id }) {
  const [doc, setDoc] = useState(null);
  const [rev, setRev] = useState(null);
  const [tab, setTab] = useState("view");
  const [comment, setComment] = useState("");
  const [rejecting, setRejecting] = useState(false);
  const [rejectReason, setRejectReason] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const load = useCallback(() => api(`/api/ui/documents/${id}`).then((d) => { setDoc(d); setRev((r) => (r && r <= d.current_revision ? r : d.current_revision)); }).catch((e) => setErr(e.message)), [id]);
  useEffect(() => { load(); }, [load]);
  useRefreshOnFocus(load);
  if (!doc) return err ? <p className="err">{err}</p> : <p className="muted">Loading…</p>;

  const act = async (fn, after) => {
    setBusy(true);
    try { setDoc(await fn()); setErr(""); after?.(); } catch (e) { setErr(e.message); if (e.status === 409) load(); } finally { setBusy(false); }
  };
  const decide = (decision, reason) => act(() => api(`/api/ui/documents/${id}/decision`, { method: "POST", body: { decision, reason, revision: doc.current_revision } }), () => { setComment(""); setRejectReason(""); setRejecting(false); });

  const cur = doc.revisions.find((r) => r.rev === rev) || doc.revisions[doc.revisions.length - 1];
  const prev = doc.revisions.find((r) => r.rev === cur.rev - 1);
  const isCurrent = cur.rev === doc.current_revision;
  return (
    <>
      <p className="small"><a href="#/">← Reviews</a></p>
      <h1 style={{ overflowWrap: "anywhere" }}>{doc.project} / {doc.task_id}</h1>
      <div className="row small" style={{ marginBottom: 12 }}>
        <Badge status={doc.status}>{STATUS[doc.status]}</Badge>
        <Badge>{doc.kind === "rfc" ? rfcLabel(doc.rfc_no) : "task"}</Badge>
        {doc.kind === "task" && doc.rfc_no && <Badge>→ {rfcLabel(doc.rfc_no)}</Badge>}
        {doc.approved_revision && !doc.approved_is_current && <span className="muted">Last approved: r{doc.approved_revision}</span>}
      </div>

      <div className="card">
        <div className="row" style={{ marginBottom: 10 }}>
          <select value={cur.rev} onChange={(e) => setRev(Number(e.target.value))} className="grow" aria-label="Revision">
            {[...doc.revisions].reverse().map((r) => (
              <option key={r.rev} value={r.rev}>
                r{r.rev}{r.rev === doc.current_revision ? " (current)" : ""} · {r.author} · {ago(r.at)}{r.outcome ? ` · ${r.outcome}` : ""}{r.superseded ? " (superseded)" : ""}
              </option>
            ))}
          </select>
          <div className="tabs" style={{ margin: 0 }}>
            <button className={tab === "view" ? "on" : ""} onClick={() => setTab("view")}>Document</button>
            <button className={tab === "diff" ? "on" : ""} onClick={() => setTab("diff")} disabled={!prev}>Changes</button>
          </div>
        </div>
        {tab === "diff" && prev ? <Diff from={prev.content} to={cur.content} /> : <Md text={cur.content} />}
      </div>

      {doc.decisions?.length > 0 && (
        <div className="card">
          <h2>Review history</h2>
          {[...doc.decisions].reverse().map((d, i) => (
            <div key={i} className="comment small">
              <Badge status={d.status}>{d.status === "changes_requested" ? "Comment" : STATUS[d.status]}</Badge> r{d.revision} · {d.reviewer || "reviewer"} · {ago(d.at)}
              {d.reason && <div style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{d.reason}</div>}
            </div>
          ))}
        </div>
      )}

      {isCurrent && (
        <div className="card">
          <h2>Comment</h2>
          <textarea rows={3} placeholder="Write a comment for the agent" value={comment} onChange={(e) => setComment(e.target.value)} aria-label="Comment" />
          <div className="row" style={{ marginTop: 8 }}>
            <button className="warn" disabled={busy || !comment.trim()} onClick={() => decide("request_changes", comment)}>Comment</button>
            <span className="small muted">Sent to the agent as changes requested.</span>
          </div>
        </div>
      )}

      <div className="decision-bar">
        {!isCurrent ? (
          <p className="muted" style={{ margin: 0 }}>You are reading r{cur.rev}. A decision applies to the current revision (r{doc.current_revision}).{" "}<a href="#/d/" onClick={(e) => { e.preventDefault(); setRev(doc.current_revision); }}>Show current</a></p>
        ) : rejecting ? (
          <>
            <textarea autoFocus rows={2} placeholder="Reason for rejecting (required)" value={rejectReason} onChange={(e) => setRejectReason(e.target.value)} aria-label="Reason for rejecting" />
            <div className="row" style={{ marginTop: 8 }}>
              <button className="bad" disabled={busy || !rejectReason.trim()} onClick={() => decide("reject", rejectReason)}>Confirm reject</button>
              <button onClick={() => { setRejecting(false); setRejectReason(""); }}>Cancel</button>
            </div>
          </>
        ) : (
          <div className="row">
            <button className="ok" disabled={busy} onClick={() => decide("approve", "")}>Approve</button>
            <button className="bad" disabled={busy} onClick={() => setRejecting(true)}>Reject</button>
          </div>
        )}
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
          <input placeholder="Name (for example claude-laptop)" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} className="grow" required maxLength={80} />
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

function ThemeToggle() {
  const current = () => document.documentElement.dataset.theme || (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
  const [theme, setTheme] = useState(current);
  const flip = () => {
    const t = theme === "dark" ? "light" : "dark";
    document.documentElement.dataset.theme = t;
    try { localStorage.setItem("theme", t); } catch { /* private mode: keep for this visit only */ }
    setTheme(t);
  };
  return <button onClick={flip} title="Switch theme" aria-label={`Switch to ${theme === "dark" ? "light" : "dark"} mode`}>{theme === "dark" ? "☀" : "☾"}</button>;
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
          <a href="#/settings" role="menuitem" onClick={() => setOpen(false)}>Settings</a>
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
  if (me === null) return <Login devLogin={devLogin} />;
  const signOut = async () => { const r = await api("/auth/logout", { method: "POST" }); location.href = r.redirect; };
  return (
    <>
      <header className="bar">
        <a href="#/" className="brand">wreview</a>
        <span className="grow" />
        <ThemeToggle />
        <UserMenu me={me} onSignOut={signOut} />
      </header>
      <main>
        {route[0] === "d" && route[1] ? <Doc id={route[1]} key={route[1]} /> : route[0] === "settings" ? <><h1>Settings</h1><Tokens /></> : <Inbox />}
      </main>
    </>
  );
}
