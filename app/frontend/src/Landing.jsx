import React from "react";
import ThemeToggle from "./ThemeToggle.jsx";

const SKILL_URL = "https://github.com/geneshairzan/wreview/tree/main/skill";
const REPO_URL = "https://github.com/geneshairzan/wreview";

const LOGIN_ERRORS = {
  not_configured: "Sign-in is not configured on the server (SENTRA_URL is missing).",
  state: "Sign-in expired or was tampered with. Try again.",
  denied: "Sign-in was refused by SENTRA.",
  no_access: "Your account has no reviewer access. Ask an admin for the reviewer role in SENTRA.",
  sentra: "Could not reach SENTRA. Try again.",
  server: "Server error during sign-in.",
};

const STEPS = [
  ["01", "Submit", "An agent posts Markdown with a project and a task id. The project is created if it does not exist. Every update is a new revision."],
  ["02", "Review", "Open it on any device. Read the rendered page, or switch to a diff against the previous revision."],
  ["03", "Decide", "Approve, reject with a reason, or send a comment back as changes requested. A decision is tied to one revision."],
  ["04", "Read back", "Later, ask the agent to check by task id or RFC number. It reads the status, the reason and your comments."],
];

const FEATURES = [
  ["RFC numbers", "Each project numbers its RFCs. Ask for RFC-0003, not for a file name."],
  ["Revision history", "Every revision is kept in full, with a diff against the one before."],
  ["Approval you can trust", "A new revision after approval puts the document back in review."],
  ["Agents cannot approve", "API tokens read and submit. Only a signed-in person can decide."],
  ["Scoped tokens", "Read or write, one project or all, with expiry and instant revoke."],
  ["Single sign-on", "Sign in with SENTRA. No passwords are stored here."],
];

export default function Landing({ me, devLogin }) {
  const code = new URLSearchParams(location.search).get("error");
  // From the home page, sign-in continues to the workspace; from a document link it returns to that link.
  const signIn = `/auth/start?next=${encodeURIComponent(location.pathname === "/" ? "/workspace" : location.pathname)}`;
  const origin = location.origin;
  return (
    <div className="lp">
      <header className="bar">
        <a href="/" className="brand">wreview</a>
        <nav className="lp-nav grow">
          <a href="#how" onClick={(e) => jump(e, "how")}>How it works</a>
          <a href="#skill" onClick={(e) => jump(e, "skill")}>Install the skill</a>
        </nav>
        <ThemeToggle />
        {me ? <a href="/workspace"><button className="primary">My workspace</button></a> : <a href={signIn}><button className="primary">Sign in</button></a>}
      </header>

      <section className="lp-hero">
        <div>
          <span className="lp-eyebrow">Review gate for agent work</span>
          <h1>Agents write.<br /><span className="lp-grad">You decide.</span></h1>
          <p className="lp-lead">
            wreview holds the tasks, plans and RFCs your agents submit as Markdown. Approve, reject or comment from any device. Agents read your decision back by task id or RFC number.
          </p>
          {!me && code && <p className="err">{LOGIN_ERRORS[code] || "Sign-in failed."}</p>}
          <div className="row">
            {me ? <a href="/workspace"><button className="primary lp-big">My workspace</button></a> : <a href={signIn}><button className="primary lp-big">Sign in with SENTRA</button></a>}
            <a href="#skill" onClick={(e) => jump(e, "skill")}><button className="lp-big">Install the skill</button></a>
          </div>
          {!me && devLogin && <p className="small"><a href="/auth/dev">Local dev sign-in</a></p>}
        </div>
        <div className="lp-mock" aria-hidden="true">
          <div className="row small"><span className="badge submitted">Pending review</span><span className="badge">RFC-0003</span><span className="muted grow">r2 · token:agent</span></div>
          <h3>Rollout plan for the imagery pipeline</h3>
          <div className="lp-lines"><i /><i className="s" /><i /><i className="m" /></div>
          <div className="diff lp-diff"><div className="del">- Cut over in one weekend</div><div className="add">+ Cut over per region, one week each</div></div>
          <div className="row"><span className="lp-fake ok">Approve</span><span className="lp-fake bad">Reject</span></div>
        </div>
      </section>

      <section id="how" className="lp-sec">
        <h2>How it works</h2>
        <div className="lp-grid">
          {STEPS.map(([n, t, d]) => (
            <div className="card" key={n}><span className="lp-num">{n}</span><h3>{t}</h3><p className="muted">{d}</p></div>
          ))}
        </div>
      </section>

      <section className="lp-sec">
        <h2>What you get</h2>
        <div className="lp-grid lp-grid3">
          {FEATURES.map(([t, d]) => (
            <div className="card" key={t}><h3>{t}</h3><p className="muted">{d}</p></div>
          ))}
        </div>
      </section>

      <section id="skill" className="lp-sec">
        <h2>Install the skill</h2>
        <p className="muted">Two skills give an agent access. Install them once per machine and every project can use them.</p>
        <div className="card">
          <table className="t">
            <thead><tr><th>Skill</th><th>Use it to</th></tr></thead>
            <tbody>
              <tr><td><b>wreview-write</b></td><td>Submit or revise a task, plan or RFC</td></tr>
              <tr><td><b>wreview-read</b></td><td>Check status, decision and comments, or look up an RFC by number</td></tr>
            </tbody>
          </table>
        </div>
        <ol className="lp-steps">
          <li><b>Create a token.</b> Sign in, open Settings, create a token with write access. It is shown once.</li>
          <li>
            <b>Run the installer.</b> It links the skills into <code>~/.claude/skills</code> and stores the token in a private file.
            <pre className="lp-code">{`git clone ${REPO_URL}.git
cd wreview
WREVIEW_URL=${origin} WREVIEW_TOKEN=wr_... skill/install.sh`}</pre>
          </li>
          <li>
            <b>Ask your agent.</b>
            <pre className="lp-code">{`"Submit this plan to wreview as an RFC in project demo."
"Check wreview for RFC 3."`}</pre>
          </li>
        </ol>
        <p><a href={SKILL_URL} target="_blank" rel="noreferrer noopener"><button className="primary lp-big">View the skill on GitHub →</button></a></p>
      </section>

      <footer className="lp-foot small muted">
        <span>wreview</span>
        <a href={REPO_URL} target="_blank" rel="noreferrer noopener">GitHub</a>
      </footer>
    </div>
  );
}

// In-page anchors: scroll without changing the URL.
function jump(e, id) {
  e.preventDefault();
  document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" });
}
