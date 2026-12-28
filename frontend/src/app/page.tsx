"use client";

import { useState } from "react";
import dynamic from "next/dynamic";
import { Phone } from "lucide-react";
import { Account } from "../components/Account";
import { ChatHeader } from "../components/ChatHeader";
import { MemberList } from "../components/MemberList";
import { MessageComposer } from "../components/MessageComposer";
import { MessageHistory } from "../components/MessageHistory";
import { ChannelSidebar, MyProfile, ServerSidebar } from "../components/Navigation";
import { useChat } from "../hooks/useChat";

const CallPanel = dynamic(() => import("../components/CallPanel"), { ssr: false });

function Call({ channel }: { channel: number }) {
  const [joined, setJoined] = useState(false);
  return joined ? <CallPanel channel={channel} leave={() => setJoined(false)} />
    : <button className="icon" aria-label="Join call" title="Join call with mic and camera off"
      onClick={() => setJoined(true)}><Phone /></button>;
}

export default function Home() {
  const { state, refresh, error, live, older, limit } = useChat();
  const [menu, setMenu] = useState(false);
  const [members, setMembers] = useState<boolean>();
  if (state === null) return <Account ready={refresh} />;
  const warning = error && <div className="error" role="alert">{error} <button className="link" onClick={() => refresh()}>Retry</button></div>;
  if (!state) return <main className="center">{warning || "Opening ChaiM..."}</main>;
  const channel = state.channels.find(c => c.id === state.active);
  const space = state.spaces.find(s => s.id === channel?.space);
  function select(id: number) {
    setMenu(false);
    void refresh(id);
  }
  return <main className="workspace" key={state.me.id}>
    <div className={`navigation ${menu || !channel ? "visible" : ""}`}>
      <ServerSidebar state={state} space={space} select={select} />
      <ChannelSidebar state={state} key={space?.id} space={space} select={select} close={() => setMenu(false)} refresh={refresh}>
        <MyProfile state={state} refresh={refresh} live={live} />
      </ChannelSidebar>
    </div>
    <section className="chat">
      {warning}
      {channel ? <>
        <ChatHeader key={channel.id} channel={channel} messages={state.messages} navigate={() => setMenu(true)}
          members={() => setMembers(current => !(current ?? window.innerWidth >= 1100))}>
          <Call channel={channel.id} key={channel.id} />
        </ChatHeader>
        <MessageHistory key={`history${channel.id}`} state={state} channel={channel}
          moderate={Boolean(space?.invite)} older={older} limit={limit} refresh={refresh} />
        <MessageComposer key={channel.id} channel={channel} refresh={refresh} />
      </> : <p className="center">Create a server or join one with an invite code.</p>}
    </section>
    {channel && members !== false && <div className={`member-panel ${members ? "visible" : ""}`}>
      <MemberList key={channel.id} state={state} space={space} refresh={refresh} close={() => setMembers(false)} />
    </div>}
  </main>;
}
