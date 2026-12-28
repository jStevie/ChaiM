import { useState } from "react";
import { Hash, Menu, MessagesSquare, Pin as PinIcon, Search, Users } from "lucide-react";
import { channelTitle, showMessage, type Channel, type Message, type Pin } from "../lib/chat";
import { Modal } from "./Common";

export function ChatHeader({ channel, messages, pins, searchEnabled, navigate, members, children }: {
  channel: Channel; messages: Message[]; pins?: Pin[]; searchEnabled: boolean; navigate: () => void; members: () => void; children?: React.ReactNode;
}) {
  const [search, setSearch] = useState(false);
  const [query, setQuery] = useState("");
  const [pinned, setPinned] = useState(false);
  const [notice, setNotice] = useState("");
  const needle = query.trim().toLowerCase();
  const matches = needle && messages.filter(m =>
    [m.display, m.body, m.filename].some(value => value?.toLowerCase().includes(needle)));
  return <header className="bar">
    <button className="icon mobile" aria-label="Open navigation" onClick={navigate}><Menu /></button>
    {channel.direct || channel.private_group ? <MessagesSquare /> : <Hash />}<h1>{channelTitle(channel)}</h1>
    {searchEnabled && <button className="icon" aria-label="Find messages" onClick={() => setSearch(true)}><Search /></button>}
    {searchEnabled && search && <Modal title="Find messages" close={() => setSearch(false)}>
      <label>Search loaded messages<input type="search" value={query} onChange={e => setQuery(e.target.value)} /></label>
      {matches && !matches.length && <p>No matches in the loaded history.</p>}
      {matches && matches.map(m => <p key={m.id}><strong>{m.display}</strong> {m.body} {m.filename}</p>)}
    </Modal>}
    {pins && <button className="icon" aria-label="Pinned messages" title="Pinned messages" onClick={() => {
      setNotice("");
      setPinned(true);
    }}><PinIcon /></button>}
    {pins && pinned && <Modal title="Pinned messages" close={() => setPinned(false)}>
      {!pins.length && <p>No pinned messages in this conversation.</p>}
      {notice && <p role="status">{notice}</p>}
      {pins.map(p => <button key={p.id} className="pin-entry" onClick={() => {
        if (showMessage(p.id)) setPinned(false);
        else setNotice("That message is older than the loaded history. Use Load earlier messages, then try again.");
      }}>
        <strong>{p.display}</strong> <time dateTime={p.created}>{new Date(p.created).toLocaleString([], {
          month: "short", day: "numeric", hour: "numeric", minute: "2-digit",
        })}</time>
        <span>{p.body || p.filename}</span>
      </button>)}
    </Modal>}
    {children}
    <button className="icon" aria-label="Toggle members" onClick={members}><Users /></button>
  </header>;
}
