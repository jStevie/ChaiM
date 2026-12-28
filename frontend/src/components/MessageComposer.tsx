import { useRef, useState, type FormEvent } from "react";
import { Send } from "lucide-react";
import { api, errorMessage, type Channel } from "../lib/chat";

export function MessageComposer({ channel, refresh }: { channel: Channel; refresh: () => Promise<void> }) {
  const [body, setBody] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const input = useRef<HTMLTextAreaElement>(null);
  async function send(event: FormEvent) {
    event.preventDefault();
    if (busy || !body.trim()) return;
    setError("");
    setBusy(true);
    try {
      await api(`channels/${channel.id}/messages`, { body });
      setBody("");
      await refresh();
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setBusy(false);
      input.current?.focus();
    }
  }
  return <div className="compose">
    {error && <p role="alert" className="error">{error}</p>}
    <form onSubmit={send}>
      <textarea ref={input} aria-label="Message" placeholder={`Message #${channel.name}`} rows={1}
        value={body} readOnly={busy} maxLength={4000} onChange={e => setBody(e.target.value)}
        onKeyDown={e => {
          if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault();
            e.currentTarget.form?.requestSubmit();
          }
        }} />
      <button className="primary" aria-label="Send message" disabled={!body.trim() || busy}><Send /></button>
    </form>
    <small>Enter to send &middot; Shift + Enter for a new line</small>
  </div>;
}
