import { useEffect, useRef, useState } from "react";
import { Hash, Pencil, Trash2 } from "lucide-react";
import { api, type Channel, type Message, type Snapshot } from "../lib/chat";
import { ActionForm, Avatar, Modal } from "./Common";

export function MessageHistory({ state, channel, older, limit, moderate, refresh }: {
  state: Snapshot; channel: Channel; older: () => void; limit: number;
  moderate: boolean; refresh: () => Promise<void>;
}) {
  const [action, setAction] = useState<{ kind: "Edit" | "Delete"; message: Message }>();
  const end = useRef<HTMLDivElement>(null);
  const stick = useRef(true);
  const last = state.messages.at(-1);
  useEffect(() => {
    if (stick.current || last?.author === state.me.id) end.current?.scrollIntoView();
  }, [last?.id, last?.author, state.me.id]);

  return <section className="history" aria-label="Message history" onScroll={e => {
    const el = e.currentTarget;
    stick.current = el.scrollHeight - el.clientHeight - el.scrollTop < 100;
  }}>
    {state.messages.length < limit ? <div className="intro">
      <div className="symbol"><Hash /></div><h2>Welcome to {channel.name}</h2>
      <p>{last ? "This is the beginning of the conversation." : "No messages yet. Say hello to get things started."}</p>
    </div> : limit < 500 ? <button className="link" onClick={older}>Load earlier messages</button>
      : <p>Showing the latest 500 messages.</p>}
    <div role="log" aria-label="Messages">
      {state.messages.map(m => <article key={m.id}>
        <Avatar name={m.display} id={m.author} />
        <div className="message">
          <strong>{m.display}</strong> <time dateTime={m.created}>{new Date(m.created).toLocaleString([], {
            month: "short", day: "numeric", hour: "numeric", minute: "2-digit",
          })}</time>{m.edited && <small> (edited)</small>}
          <div className="body">{m.body}</div>
        </div>
        <div className="actions">
          {m.author === state.me.id && <button className="icon" aria-label="Edit message"
            onClick={() => setAction({ kind: "Edit", message: m })}><Pencil /></button>}
          {(m.author === state.me.id || moderate) && <button className="icon" aria-label="Delete message"
            onClick={() => setAction({ kind: "Delete", message: m })}><Trash2 /></button>}
        </div>
      </article>)}
    </div>
    <div ref={end} />
    {action && <Modal title={`${action.kind} message`} close={() => setAction(undefined)}>
      <ActionForm label={action.kind === "Edit" ? "Save message" : "Confirm deletion"} submit={async fields => {
        await api(`messages/${action.message.id}`, action.kind === "Edit" ? Object.fromEntries(fields) : undefined,
          action.kind === "Edit" ? "PATCH" : "DELETE");
        setAction(undefined);
        await refresh();
      }}>
        {action.kind === "Edit" ? <textarea name="body" aria-label="Edit text" required maxLength={4000}
          defaultValue={action.message.body} /> : <p>This permanently removes the message for everyone.</p>}
      </ActionForm>
    </Modal>}
  </section>;
}
