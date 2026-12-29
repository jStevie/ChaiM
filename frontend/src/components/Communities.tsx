import { useState } from "react";
import { Home, Plus, Settings } from "lucide-react";
import { api, type Community, type Snapshot } from "../lib/chat";
import { ActionForm, Avatar, ContextMenu, Modal } from "./Common";
import type { Navigate } from "./Navigation";

const presenceNames = { online: "Online", idle: "Idle", focus: "Focus", dnd: "Do not disturb", invisible: "Invisible" };

export function CommunityBar({ state, select, home, openHome, refresh }: {
  state: Snapshot; select: Navigate; home: boolean; openHome: () => void; refresh: () => Promise<void>;
}) {
  const [profile, setProfile] = useState(false);
  const [presence, setPresence] = useState(state.me.presence);
  const [status, setStatus] = useState(state.me.status);
  const [saved, setSaved] = useState(false);
  const [menu, setMenu] = useState<{ community: typeof state.communities[number]; x: number; y: number }>();
  return <nav className="community-rail" aria-label="Communities">
    <button className="rail-home" aria-current={home} aria-label="Home" title="Home" onClick={openHome}><Home /></button>
    <button className={`rail-profile presence-${state.me.presence}`} aria-label="Your status and profile"
      title={`${state.me.display}${state.me.status ? ` — ${state.me.status}` : ""}`} onClick={() => {
        setProfile(true);
        setSaved(false);
      }}><Avatar name={state.me.display} id={state.me.id} /><span className="presence-dot" /></button>
    {state.flags.communities && state.me.identified && state.flags.communityBar && state.communities.map(community => {
      const channels = state.channels.filter(c => c.community_id === community.id);
      const unread = channels.reduce((n, c) => n + c.unread, 0);
      const mentioned = state.flags.mentions && channels.some(c => c.mentions > 0);
      return <button key={community.id} title={community.name} aria-label={community.name}
        aria-current={channels.some(c => c.id === state.active)} disabled={!channels.length} onClick={() => select(channels[0].id)}
        onContextMenu={event => {
          event.preventDefault();
          setMenu({ community, x: event.clientX, y: event.clientY });
        }}>
        {community.name.slice(0, 2).toUpperCase()}
        {state.flags.communityUnread && unread > 0 ? <b className={mentioned ? "mention-count" : undefined}>{unread}</b>
          : mentioned && <b className="mention-count" aria-label="Unread mentions">@</b>}
      </button>;
    })}
    {menu && <ContextMenu x={menu.x} y={menu.y} close={() => setMenu(undefined)} actions={[
      { label: `Open ${menu.community.name}`, run: () => {
        const channel = state.channels.find(c => c.community_id === menu.community.id);
        if (channel) select(channel.id);
      } },
      { label: "Copy invitation", disabled: !state.flags.copyInvite, run: () => {
        void navigator.clipboard.writeText(menu.community.invite);
      } },
    ]} />}
    {profile && <Modal title="Status and profile" close={() => setProfile(false)}>
      <p>Signed in as <strong>@{state.me.primary_nickname ?? state.me.username}</strong></p>
      {saved && <p role="status">Status saved.</p>}
      {state.me.identified ? <ActionForm label="Save status" submit={async () => {
        await api("profile", {
          display: state.me.display,
          bio: state.me.bio,
          presence,
          status,
        });
        await refresh();
        setSaved(true);
      }}>
        <label>Presence<select value={presence} onChange={e => setPresence(e.target.value as typeof presence)}>
          {Object.entries(presenceNames).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select></label>
        <label>Custom status<input value={status} onChange={e => setStatus(e.target.value)}
          maxLength={80} placeholder="What are you up to?" /></label>
      </ActionForm> : <p>Identify a registered nickname in My settings to set a persistent status.</p>}
      <small>Focus is intended for mentions only. Do not disturb suppresses optional notifications; Invisible hides your online state.</small>
    </Modal>}
  </nav>;
}

export function CommunityEntry({ state, select }: { state: Snapshot; select: Navigate }) {
  const [open, setOpen] = useState(false);
  const { flags } = state;
  async function submit(path: string, fields: FormData) {
    const id = await api<number>(path, Object.fromEntries(fields));
    setOpen(false);
    select(id);
  }
  if (!(flags.createCommunity || flags.joinCommunity)) return null;
  return <>
    <button className="link" onClick={() => setOpen(true)}><Plus /> Communities</button>
    {open && <Modal title="Communities" close={() => setOpen(false)}>
      {flags.createCommunity && <ActionForm label="Create Community" submit={fields => submit("communities", fields)}>
        <label>Community name<input name="name" required maxLength={50} /></label>
      </ActionForm>}
      {flags.joinCommunity && <ActionForm label="Join Community" submit={fields => submit("communities/join", fields)}>
        <label>Invitation code<input name="invite" required /></label>
      </ActionForm>}
    </Modal>}
  </>;
}

export function CommunityHeading({ community, state, refresh, select }: {
  community: Community; state: Snapshot; refresh: () => Promise<void>; select: Navigate;
}) {
  const [open, setOpen] = useState(false);
  const [copied, setCopied] = useState(false);
  const { flags } = state;
  const owner = community.role === "owner";
  const path = `communities/${community.id}`;
  return <>
    <div className="row community-heading">
      <h3>{community.name}</h3>
      <button className="icon" aria-label={`${community.name} Community settings`} onClick={() => setOpen(true)}><Settings /></button>
    </div>
    {open && <Modal title={community.name} close={() => setOpen(false)}>
      <p>{owner ? "Community Owner" : community.role === "moderator" ? "Community Moderator" : "Community member"}</p>
      {owner && <ActionForm label="Save discovery settings" submit={async fields => {
        await api(`${path}`, {
          description: fields.get("description"),
          listed: fields.has("listed"),
        }, "PATCH");
        await refresh();
        setOpen(false);
      }}>
        <label>Description<textarea name="description" defaultValue={community.description} maxLength={280} /></label>
        <label className="choice"><input type="checkbox" name="listed" defaultChecked={community.listed} />
          Show this Community in local discovery</label>
      </ActionForm>}
      {flags.copyInvite && <ActionForm label={copied ? "Copied" : "Copy invitation"} submit={async () => {
        await navigator.clipboard.writeText(community.invite);
        setCopied(true);
      }}>
        <label>Invitation code<input readOnly value={community.invite} onFocus={e => e.target.select()} /></label>
        {!flags.joinCommunity && <small>Invitation joining is currently turned off.</small>}
      </ActionForm>}
      {owner && flags.replaceInvite && <ActionForm label="Replace invitation" submit={async () => {
        await api(`${path}/invite`, {});
        setCopied(false);
        await refresh();
      }}>
        <label className="choice"><input type="checkbox" required /> Invalidate the previous code</label>
      </ActionForm>}
      {community.role !== "member" && flags.communityChannels &&
        <ActionForm label="Create Community channel" submit={async fields => {
          const id = await api<number>(`${path}/channels`, Object.fromEntries(fields));
          setOpen(false);
          select(id);
        }}>
          <label>Channel name<input name="name" required maxLength={40} /></label>
        </ActionForm>}
      {owner && flags.restoreMember && state.bans.filter(b => b.community_id === community.id).map(b =>
        <ActionForm key={b.id} label={`Restore ${b.name}`} submit={async () => {
          await api(`${path}/role`, { user: b.id, role: "member" });
          await refresh();
        }} />)}
    </Modal>}
  </>;
}
