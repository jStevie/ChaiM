import { useState } from "react";
import { Compass, Hash, Menu, MessagesSquare, StickyNote, Users } from "lucide-react";
import { api, errorMessage } from "../lib/chat";
import type { Navigate } from "./Navigation";
import { channelTitle, type Snapshot } from "../lib/chat";

export function HomeView({ state, select, navigate }: { state: Snapshot; select: Navigate; navigate: () => void }) {
  const [error, setError] = useState("");
  const [joining, setJoining] = useState<number>();
  const direct = state.channels.filter(c => c.direct || c.private_group);
  const community = state.channels.filter(c => c.community_id);
  const popular = [...state.channels].sort((a, b) => b.unread - a.unread || a.id - b.id).slice(0, 6);
  return <section className="home-view">
    <header className="home-heading">
      <button className="icon mobile" aria-label="Open navigation" onClick={navigate}><Menu /></button>
      <div><span className="eyebrow">Home</span><h1>Welcome back, {state.flags.displayNames ? state.me.display : state.me.username}.</h1></div>
      <p>{state.me.status || "Pick up where you left off."}</p>
    </header>
    <div className="home-content">
      <button className="home-note" onClick={async () => select(await api<number>("notes", {}))}>
        <StickyNote /><span><strong>Saved Notes</strong><small>Keep private notes for yourself.</small></span>
      </button>
      <section className="home-section">
        <div className="home-section-title"><MessagesSquare /><div><h2>Conversations</h2><p>Direct messages and private groups</p></div></div>
        <div className="home-list">
          {direct.length ? direct.map(channel => <button key={channel.id} className="home-entry" onClick={() => select(channel.id)}>
            <MessagesSquare /><span><strong>{channelTitle(channel)}</strong><small>{channel.unread ? `${channel.unread} unread` : "Open conversation"}</small></span>
            {channel.mentions > 0 && <b className="mention-count">@{channel.mentions}</b>}
          </button>) : <p>No direct messages or groups yet.</p>}
        </div>
      </section>
      <section className="home-section">
        <div className="home-section-title"><Compass /><div><h2>Jump back in</h2><p>Recent and unread conversations</p></div></div>
        <div className="home-list">
          {popular.map(channel => <button key={channel.id} className="home-entry" onClick={() => select(channel.id)}>
            {channel.direct || channel.private_group ? <MessagesSquare /> : <Hash />}
            <span><strong>{channelTitle(channel)}</strong><small>{channel.unread ? `${channel.unread} unread` : "Open"}</small></span>
            {channel.mentions > 0 && <b className="mention-count">@{channel.mentions}</b>}
          </button>)}
        </div>
      </section>
      <section className="home-section">
        <div className="home-section-title"><Users /><div><h2>Your Communities</h2><p>Choose a Community from the navigation rail</p></div></div>
        <div className="home-list">
          {state.communities.length ? state.communities.map(item => {
            const first = community.find(c => c.community_id === item.id);
            return <button key={item.id} className="home-entry" disabled={!first} onClick={() => first && select(first.id)}>
              <span className="home-community-mark">{item.name.slice(0, 2).toUpperCase()}</span>
              <span><strong>{item.name}</strong><small>{first ? "Open Community" : "No channels available"}</small></span>
            </button>;
          }) : <p>No Communities joined yet.</p>}
        </div>
      </section>
      {state.discoveries.length > 0 && <section className="home-section">
        <div className="home-section-title"><Compass /><div><h2>Discover Communities</h2><p>Join listed Communities on this ChaiM instance</p></div></div>
        {error && <p className="error" role="alert">{error}</p>}
        <div className="home-discovery">
          {state.discoveries.map(item => <div className="discovery-card" key={item.id}>
            <span className="home-community-mark">{item.name.slice(0, 2).toUpperCase()}</span>
            <div><strong>{item.name}</strong><small>{item.members} members</small>
              <p>{item.description || "A listed ChaiM Community."}</p></div>
            <button className="primary" disabled={joining === item.id} onClick={async () => {
              setJoining(item.id);
              setError("");
              try {
                select(await api<number>(`communities/${item.id}/join`, {}));
              } catch (cause) {
                setError(errorMessage(cause));
              } finally {
                setJoining(undefined);
              }
            }}>{joining === item.id ? "Joining..." : "Join"}</button>
          </div>)}
        </div>
      </section>}
    </div>
  </section>;
}
