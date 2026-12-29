"use client";

import { useEffect, useState } from "react";
import dynamic from "next/dynamic";
import { Phone } from "lucide-react";
import { Account } from "../components/Account";
import { ChatHeader } from "../components/ChatHeader";
import { HomeView } from "../components/Home";
import { MemberList } from "../components/MemberList";
import { MessageComposer } from "../components/MessageComposer";
import { MessageHistory } from "../components/MessageHistory";
import { ChannelSidebar, MyProfile } from "../components/Navigation";
import { Setup } from "../components/Setup";
import { useChat } from "../hooks/useChat";
import type { Flags, Message } from "../lib/chat";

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
  const [reply, setReply] = useState<{ channel: number; message: Message }>();
  const [home, setHome] = useState(true);
  useEffect(() => {
    if (!state) return;
    document.documentElement.dataset.theme = localStorage.getItem(`theme:${state.identity}`) || "dark";
    document.documentElement.dataset.compact = localStorage.getItem(`compact:${state.identity}`) === "yes" ? "yes" : "no";
  }, [state?.identity]);
  useEffect(() => {
    if (!("serviceWorker" in navigator)) return;
    navigator.serviceWorker.register("/sw.js").catch(error => {
      console.error("ChaiM service worker registration failed:", error);
    });
  }, []);
  if (state === null && entry) return entry.setup
    ? <Setup preset={entry.preset} ready={refresh} />
    : <Account options={entry} ready={refresh} />;
  const warning = error && <div className="error" role="alert">{error} <button className="link" onClick={() => refresh()}>Retry</button></div>;
  if (!state) return <main className="center">{warning || "Opening ChaiM..."}</main>;
  const channel = state.channels.find(c => c.id === state.active);
  const writable = channel?.can_send;
  const replying = state.flags.replies && reply?.channel === channel?.id ? reply?.message : undefined;
  function select(id: number) {
    setHome(false);
    setMenu(false);
    void refresh(id);
  }
  return <main className="workspace" key={state.identity}>
    <div className={`navigation ${menu || !channel ? "visible" : ""}`}>
      <ChannelSidebar state={state} select={select} close={() => setMenu(false)} refresh={refresh}
        home={home} openHome={() => { setHome(true); setMenu(false); }}>
        <MyProfile state={state} refresh={refresh} live={live} />
      </ChannelSidebar>
    </div>
    <section className="chat">
      {warning}
      {home ? <HomeView state={state} select={select} navigate={() => setMenu(true)} /> : channel ? <>
        <ChatHeader key={channel.id} channel={channel} messages={state.messages} pins={state.flags.pins ? state.pins : undefined}
          searchEnabled={state.flags.search} navigate={() => setMenu(true)}
          members={() => setMembers(current => !(current ?? window.innerWidth >= 1100))}>
          {state.flags.calls && writable && <Call channel={channel.id} flags={state.flags} key={channel.id} />}
        </ChatHeader>
        <MessageHistory key={`history${channel.id}`} state={state} channel={channel}
          moderate={channel.role === "owner" || channel.role === "moderator"}
          reply={writable ? message => setReply({ channel: channel.id, message }) : undefined}
          older={older} limit={limit} refresh={refresh} />
        {writable ? <MessageComposer key={channel.conversation_key} paused={paused} channel={channel} state={state} refresh={refresh} select={select}
          reply={replying} cancelReply={() => setReply(undefined)} />
          : <p className="compose">This private history is read-only. The recipient is unavailable or messaging requires accepted friends.</p>}
      </> : <p className="center">Use the sidebar to join a conversation.</p>}
    </section>
    {!home && channel && members !== false && <div className={`member-panel ${members ? "visible" : ""}`}>
      <MemberList key={channel.id} state={state} refresh={refresh} close={() => setMembers(false)} select={select} />
    </div>}
  </main>;
}
