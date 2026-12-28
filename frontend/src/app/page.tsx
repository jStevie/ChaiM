"use client";

import { useState } from "react";
import dynamic from "next/dynamic";
import { Phone } from "lucide-react";
import { Account } from "../components/Account";
import { ChatHeader } from "../components/ChatHeader";
import { MemberList } from "../components/MemberList";
import { MessageComposer } from "../components/MessageComposer";
import { MessageHistory } from "../components/MessageHistory";
import { ChannelSidebar, MyProfile } from "../components/Navigation";
import { Setup } from "../components/Setup";
import { useChat } from "../hooks/useChat";
import type { Flags } from "../lib/chat";

const CallPanel = dynamic(() => import("../components/CallPanel"), { ssr: false });

function Call({ channel, flags }: { channel: number; flags: Flags }) {
  const [joined, setJoined] = useState(false);
  return joined ? <CallPanel channel={channel} flags={flags} leave={() => setJoined(false)} />
    : <button className="icon" aria-label="Join call" title="Join call with mic and camera off"
      onClick={() => setJoined(true)}><Phone /></button>;
}

export default function Home() {
  const { state, entry, refresh, error, paused, live, older, limit } = useChat();
  const [menu, setMenu] = useState(false);
  const [members, setMembers] = useState<boolean>();
  if (state === null && entry) return entry.setup
    ? <Setup preset={entry.preset} ready={refresh} />
    : <Account options={entry} ready={refresh} />;
  const warning = error && <div className="error" role="alert">{error} <button className="link" onClick={() => refresh()}>Retry</button></div>;
  if (!state) return <main className="center">{warning || "Opening ChaiM..."}</main>;
  const channel = state.channels.find(c => c.id === state.active);
  const writable = channel?.can_send;
  function select(id: number) {
    setMenu(false);
    void refresh(id);
  }
  return <main className="workspace" key={state.identity}>
    <div className={`navigation ${menu || !channel ? "visible" : ""}`}>
      <ChannelSidebar state={state} select={select} close={() => setMenu(false)} refresh={refresh}>
        <MyProfile state={state} refresh={refresh} live={live} />
      </ChannelSidebar>
    </div>
    <section className="chat">
      {warning}
      {channel ? <>
        <ChatHeader key={channel.id} channel={channel} messages={state.messages} searchEnabled={state.flags.search} navigate={() => setMenu(true)}
          members={() => setMembers(current => !(current ?? window.innerWidth >= 1100))}>
          {state.flags.calls && writable && <Call channel={channel.id} flags={state.flags} key={channel.id} />}
        </ChatHeader>
        <MessageHistory key={`history${channel.id}`} state={state} channel={channel}
          moderate={channel.role === "owner" || channel.role === "moderator"}
          older={older} limit={limit} refresh={refresh} />
        {writable ? <MessageComposer key={channel.conversation_key} paused={paused} channel={channel} state={state} refresh={refresh} select={select} />
          : <p className="compose">This private history is read-only. The recipient is unavailable or messaging requires accepted friends.</p>}
      </> : <p className="center">Use the sidebar to join a conversation.</p>}
    </section>
    {channel && members !== false && <div className={`member-panel ${members ? "visible" : ""}`}>
      <MemberList key={channel.id} state={state} refresh={refresh} close={() => setMembers(false)} select={select} />
    </div>}
  </main>;
}
