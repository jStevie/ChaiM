import { Hash, Menu, Users } from "lucide-react";
import type { Channel } from "../lib/chat";

export function ChatHeader({ channel, navigate, members, children }: {
  channel: Channel; navigate: () => void; members: () => void; children?: React.ReactNode;
}) {
  return <header className="bar">
    <button className="icon mobile" aria-label="Open navigation" onClick={navigate}><Menu /></button>
    <Hash /><h1>{channel.name}</h1>
    {children}
    <button className="icon" aria-label="Toggle members" onClick={members}><Users /></button>
  </header>;
}
