import { useState } from "react";
import { Hash, Menu, MessagesSquare, Pin as PinIcon, Search, Users, X } from "lucide-react";
import { channelTitle, showMessage, type Channel, type Message, type Pin } from "../lib/chat";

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
    {searchEnabled && <button className="icon" aria-label="Find messages" onClick={() => {
      setNotice("");
      setPinned(false);
      setSearch(true);
    }}><Search /></button>}
    {searchEnabled && search && <aside className="utility-panel" aria-label="Search messages">
      <div className="utility-panel-heading"><h2>Search</h2>
        <button className="icon" aria-label="Close search" onClick={() => setSearch(false)}><X /></button></div>
      <label>Search loaded messages<input type="search" autoFocus value={query} onChange={e => setQuery(e.target.value)} /></label>
      {notice && <p role="status">{notice}</p>}
      {matches && !matches.length && <p>No matches in the loaded history.</p>}
      {matches && <div className="utility-results">{matches.map(m => <button key={m.id} onClick={() => {
        if (showMessage(m.id)) setSearch(false);
        else setNotice("Load more history to find this message.");
      }}><strong>{m.display}</strong><span>{m.body || m.filename}</span></button>)}</div>}
    </aside>}
    {pins && <button className="icon" aria-label="Pinned messages" title="Pinned messages" onClick={() => {
      setNotice("");
      setSearch(false);
      setPinned(true);
    }}><PinIcon /></button>}
    {pins && pinned && <aside className="utility-panel" aria-label="Pinned messages">
      <div className="utility-panel-heading"><h2>Pinned messages</h2>
        <button className="icon" aria-label="Close pinned messages" onClick={() => setPinned(false)}><X /></button></div>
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
    </aside>}
    {children}
    <button className="icon" aria-label="Toggle members" onClick={members}><Users /></button>
  </header>;
}
