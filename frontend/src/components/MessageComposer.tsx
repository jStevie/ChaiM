import { useRef, useState, type FormEvent } from "react";
import { Paperclip, Send, Smile, X } from "lucide-react";
import { api, errorMessage, reactions, type Channel } from "../lib/chat";

export function MessageComposer({ channel, refresh }: { channel: Channel; refresh: () => Promise<void> }) {
  const [body, setBody] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const input = useRef<HTMLTextAreaElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File>();
  const [emoji, setEmoji] = useState(false);
  function pick(gif: boolean) {
    if (!picker.current) return;
    picker.current.accept = gif ? "image/gif" : "";
    picker.current.click();
  }
  async function send(event: FormEvent) {
    event.preventDefault();
    if (busy || (!file && !body.trim())) return;
    setError("");
    setBusy(true);
    try {
      const form = new FormData();
      if (file) {
        form.append("file", file);
        form.append("body", body);
      }
      await api(`channels/${channel.id}/messages`, file ? form : { body });
      setFile(undefined);
      setEmoji(false);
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
    {emoji && <div className="emoji">{[...Object.values(reactions), "\u{1f604}", "\u{1f44b}", "\u{1f64c}", "\u{1f680}", "\u{1f525}", "\u{1f60e}"].map(symbol =>
      <button key={symbol} disabled={busy} onClick={() => {
        const text = input.current!;
        setBody(body.slice(0, text.selectionStart) + symbol + body.slice(text.selectionEnd));
        text.focus();
      }}>{symbol}</button>)}</div>}
    {file && <div className="row">{file.name}<button className="icon" disabled={busy}
      aria-label="Remove attachment" onClick={() => setFile(undefined)}><X /></button></div>}
    <input hidden ref={picker} type="file" onChange={event => {
      const chosen = event.target.files?.[0];
      if (chosen && chosen.size <= 5 * 1024 * 1024 && chosen.size > 0) {
        setFile(chosen);
        setError("");
      } else {
        setError("Choose a non-empty file up to 5 MB.");
      }
      event.target.value = "";
    }} />
    <form onSubmit={send}>
      <button disabled={busy} type="button" className="icon" aria-label="Attach file" title="Attach file (5 MB)" onClick={() => pick(false)}><Paperclip /></button>
      <textarea ref={input} aria-label="Message" placeholder={`Message #${channel.name}`} rows={1}
        value={body} readOnly={busy} maxLength={4000} onChange={e => setBody(e.target.value)}
        onKeyDown={e => {
          if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault();
            e.currentTarget.form?.requestSubmit();
          }
        }} />
      <button disabled={busy} type="button" className="icon gif" aria-label="Upload GIF" title="Upload a GIF" onClick={() => pick(true)}>GIF</button>
      <button type="button" className="icon" aria-label="Emoji" aria-expanded={emoji} onClick={() => setEmoji(!emoji)}><Smile /></button>
      <button className="primary" aria-label="Send message" disabled={(!file && !body.trim()) || busy}><Send /></button>
    </form>
    <small>Enter to send &middot; Shift + Enter for a new line</small>
  </div>;
}
