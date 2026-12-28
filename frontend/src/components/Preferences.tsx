import { useState } from "react";
import { errorMessage } from "../lib/chat";

export function Preferences({ user }: { user: number }) {
  const [alerts, setAlerts] = useState(localStorage.getItem(`alerts:${user}`) === "yes");
  const [error, setError] = useState("");
  async function notifications(checked: boolean) {
    setError("");
    try {
      if (checked && (!("Notification" in window) || await Notification.requestPermission() !== "granted")) {
        setError("Notifications are unavailable or blocked. Check your browser settings.");
        return;
      }
      localStorage.setItem(`alerts:${user}`, checked ? "yes" : "no");
      setAlerts(checked);
    } catch (cause) {
      setError(errorMessage(cause));
    }
  }
  return <div className="stack">
    <label>Theme on this device
      <select defaultValue={document.documentElement.dataset.theme} onChange={event => {
        localStorage.setItem(`theme:${user}`, event.target.value);
        document.documentElement.dataset.theme = event.target.value;
      }}>
        <option value="light">Daylight</option>
        <option value="dark">Midnight</option>
        <option value="contrast">High contrast</option>
      </select>
    </label>
    <label className="choice"><input type="checkbox" checked={alerts} onChange={e => notifications(e.target.checked)} />
      Desktop alerts while ChaiM is open</label>
    {error && <p className="error" role="alert">{error}</p>}
  </div>;
}
