import { useEffect, useMemo, useRef, useState } from "react";
import { CornerUpLeft, Hash, Pencil, Pin, PinOff, Reply, Smile, Trash2 } from "lucide-react";
import { api, channelTitle, errorMessage, reactions, showMessage, type Channel, type Message, type Snapshot } from "../lib/chat";
import { ActionForm, Avatar, ContextMenu, Modal } from "./Common";
import { Formatted } from "./Formatted";

export function MessageHistory({ state, channel, older, limit, moderate, refresh, reply }: {
  state: Snapshot; channel: Channel; older: () => void; limit: number;
  moderate: boolean; refresh: () => Promise<void>; reply?: (message: Message) => void;
}) {
  const [action, setAction] = useState<{ kind: "Edit" | "Delete"; message: Message }>();
  const [picker, setPicker] = useState<number>();
  const [error, setError] = useState("");
  const [menu, setMenu] = useState<{ message: Message; x: number; y: number }>();
  const { flags } = state;
  const people = useMemo(() => new Set(state.members.map(p => p.username.toLowerCase())), [state.members]);
  const text = { formatting: flags.formatting, mentions: flags.mentions, people, me: state.me.username.toLowerCase() };
  const pinnable = flags.pins && channel.can_send && (moderate || channel.direct || channel.private_group);
  async function run(task: () => Promise<unknown>) {
    setError("");
    try {
      await task();
      await refresh();
    } catch (cause) {
      setError(errorMessage(cause));
    }
  }
  async function react(m: Message, emoji: string) {
    setPicker(undefined);
    await run(() => api(`messages/${m.id}/react`, { emoji, add: !m.reactions.some(r => r.emoji === emoji && r.mine) }));
  }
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
      <div className="symbol">{channel.direct || channel.private_group ? null : <Hash />}</div><h2>Welcome to {channelTitle(channel)}</h2>
      <p>{last ? "This is the beginning of the conversation." : "No messages yet. Say hello to get things started."}</p>
    </div> : limit < 500 ? <button className="link" onClick={older}>Load earlier messages</button>
      : <p>Showing the latest 500 messages.</p>}
    <div role="log" aria-label="Messages">
      {state.messages.map(m => <article key={m.id} id={`message-${m.id}`} className={m.mentioned ? "mentioned" : undefined}
        onContextMenu={event => {
          event.preventDefault();
          setMenu({ message: m, x: event.clientX, y: event.clientY });
        }}>
        <Avatar name={m.display} id={m.author} />
        <div className="message">
          {m.reply_to !== null && <button type="button" className="reply-quote" onClick={() => {
            if (!showMessage(m.reply_to!)) setError("The original message isn't loaded. Use Load earlier messages to find it.");
          }}>
            <CornerUpLeft />{m.reply_display === null ? <em>Original message unavailable</em>
              : <><strong>{m.reply_display}</strong><span>{m.reply_body || "Attachment"}</span></>}
          </button>}
          <strong>{m.display}</strong> <time dateTime={m.created}>{new Date(m.created).toLocaleString([], {
            month: "short", day: "numeric", hour: "numeric", minute: "2-digit",
          })}</time>{m.edited && <small> (edited)</small>}{m.pinned && <small className="pinned"><Pin /> Pinned</small>}
          <div className="body"><Formatted text={m.body} {...text} /></div>
          {m.filename && <a className="attachment" href={`/api/files/${m.id}`} download={m.filename}>
            {m.mime?.startsWith("image/") && <img loading="lazy" alt={m.filename} src={`/api/files/${m.id}`} />}
            {m.filename}
          </a>}
          {state.flags.reactions && m.reactions.map(r => <button className="reaction" key={r.emoji} disabled={!channel.can_send} aria-pressed={r.mine}
            onClick={() => react(m, r.emoji)}>{reactions[r.emoji]} {r.count}</button>)}
          {channel.can_send && state.flags.reactions && picker === m.id && <div className="emoji">
            {Object.entries(reactions).map(([key, symbol]) => <button key={key} aria-label={`React ${key}`}
              onClick={() => react(m, key)}>{symbol}</button>)}
          </div>}
        </div>
        <div className="actions">
          {channel.can_send && flags.replies && reply && <button className="icon" aria-label="Reply" onClick={() => reply(m)}><Reply /></button>}
          {channel.can_send && state.flags.reactions && <button className="icon" aria-label="React" onClick={() => setPicker(picker === m.id ? undefined : m.id)}><Smile /></button>}
          {pinnable && <button className="icon" aria-label={m.pinned ? "Unpin message" : "Pin message"}
            onClick={() => run(() => api(`messages/${m.id}/pin`, { pinned: !m.pinned }))}>{m.pinned ? <PinOff /> : <Pin />}</button>}
          {channel.can_send && m.author === state.me.id && <button className="icon" aria-label="Edit message"
            onClick={() => setAction({ kind: "Edit", message: m })}><Pencil /></button>}
          {channel.can_send && (m.author === state.me.id || moderate) && <button className="icon" aria-label="Delete message"
            onClick={() => setAction({ kind: "Delete", message: m })}><Trash2 /></button>}
        </div>
      </article>)}
    </div>
    {menu && <ContextMenu x={menu.x} y={menu.y} close={() => setMenu(undefined)} actions={[
      { label: "Reply", disabled: !channel.can_send || !flags.replies || !reply, run: () => reply?.(menu.message) },
      { label: menu.message.pinned ? "Unpin message" : "Pin message", disabled: !pinnable,
        run: () => { void run(() => api(`messages/${menu.message.id}/pin`, { pinned: !menu.message.pinned })); } },
      { label: "Add reaction", disabled: !channel.can_send || !state.flags.reactions,
        run: () => setPicker(menu.message.id) },
      { label: "Copy message text", run: () => { void navigator.clipboard.writeText(menu.message.body); } },
      { label: "Edit message", disabled: !channel.can_send || menu.message.author !== state.me.id,
        run: () => setAction({ kind: "Edit", message: menu.message }) },
      { label: "Delete message", disabled: !channel.can_send ||
        (menu.message.author !== state.me.id && !moderate),
        run: () => setAction({ kind: "Delete", message: menu.message }) },
    ]} />}
    {error && <p role="alert" className="error">{error}</p>}
    <div ref={end} />
    {action && channel.can_send && (action.message.author === state.me.id || moderate) && <Modal title={`${action.kind} message`} close={() => setAction(undefined)}>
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
