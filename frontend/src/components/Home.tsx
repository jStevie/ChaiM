import { useState } from "react";
import { Compass, Hash, MessagesSquare, StickyNote, Users } from "lucide-react";
import { api, errorMessage } from "../lib/chat";
import type { Navigate } from "./Navigation";
import { channelTitle, type Snapshot } from "../lib/chat";

export function HomeView({ state, select }: { state: Snapshot; select: Navigate }) {
  const [error, setError] = useState("");
  const [joining, setJoining] = useState<number>();
  const direct = state.channels.filter(c => c.direct || c.private_group);
  const community = state.channels.filter(c => c.community_id);
  const popular = [...state.channels].sort((a, b) => b.unread - a.unread || a.id - b.id).slice(0, 6);
  return <section className="home-view">
    <header className="home-heading">
      <div><small>Welcome back</small><h1>{state.flags.displayNames ? state.me.display : state.me.username}</h1></div>
      <p>{state.me.status || "Pick up where you left off."}</p>
    </header>
    <div className="home-grid">
      <button className="home-note" onClick={async () => select(await api<number>("notes", {}))}>
        <StickyNote /><span><strong>Saved Notes</strong><small>Keep private notes for yourself.</small></span>
      </button>
      <section>
        <h2><MessagesSquare /> Conversations</h2>
        {direct.length ? direct.map(channel => <button key={channel.id} className="home-entry" onClick={() => select(channel.id)}>
          <MessagesSquare /><span><strong>{channelTitle(channel)}</strong><small>{channel.unread ? `${channel.unread} unread` : "Open conversation"}</small></span>
        </button>) : <p>No direct messages or groups yet.</p>}
      </section>
      <section>
        <h2><Users /> Communities</h2>
        {state.communities.length ? state.communities.map(item => {
          const first = community.find(c => c.community_id === item.id);
          return <button key={item.id} className="home-entry" disabled={!first} onClick={() => first && select(first.id)}>
            <strong>{item.name.slice(0, 2).toUpperCase()}</strong>
            <span><strong>{item.name}</strong><small>{first ? "Open Community" : "No channels available"}</small></span>
          </button>;
        }) : <p>No Communities joined yet.</p>}
      </section>
      <section className="home-wide">
        <h2><Compass /> Jump back in</h2>
        <div className="home-recent">
          {popular.map(channel => <button key={channel.id} className="home-entry" onClick={() => select(channel.id)}>
            {channel.direct || channel.private_group ? <MessagesSquare /> : <Hash />}
            <span><strong>{channelTitle(channel)}</strong><small>{channel.unread ? `${channel.unread} unread` : "Open"}</small></span>
          </button>)}
        </div>
      </section>
      {state.discoveries.length > 0 && <section className="home-wide">
        <h2><Compass /> Discover Communities</h2>
        {error && <p className="error" role="alert">{error}</p>}
        <div className="home-recent">
          {state.discoveries.map(item => <div className="discovery-card" key={item.id}>
            <strong>{item.name}</strong><small>{item.members} members</small>
            <p>{item.description || "A listed ChaiM Community."}</p>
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
