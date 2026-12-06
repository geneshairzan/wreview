import React, { useState } from "react";

// Follows the system until used; then data-theme (saved in localStorage) wins. See styles.css and main.jsx.
export default function ThemeToggle() {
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
