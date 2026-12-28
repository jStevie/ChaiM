import { useState } from "react";
import { Hash, Menu, MessagesSquare, Search, Users } from "lucide-react";
import { channelTitle, type Channel, type Message } from "../lib/chat";
import { Modal } from "./Common";

export function ChatHeader({ channel, messages, searchEnabled, navigate, members, children }: {
  channel: Channel; messages: Message[]; searchEnabled: boolean; navigate: () => void; members: () => void; children?: React.ReactNode;
}) {
  const [search, setSearch] = useState(false);
  const [query, setQuery] = useState("");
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
    {children}
    <button className="icon" aria-label="Toggle members" onClick={members}><Users /></button>
  </header>;
}
