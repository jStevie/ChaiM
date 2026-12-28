import { useState } from "react";
import { Plus, Settings } from "lucide-react";
import { api, type Community, type Snapshot } from "../lib/chat";
import { ActionForm, Modal } from "./Common";
import type { Navigate } from "./Navigation";

export function CommunityBar({ state, select }: { state: Snapshot; select: Navigate }) {
  return <nav className="community-rail" aria-label="Communities">
    {state.communities.map(community => {
      const channels = state.channels.filter(c => c.community_id === community.id);
      const unread = channels.reduce((n, c) => n + c.unread, 0);
      return <button key={community.id} title={community.name} aria-label={community.name}
        aria-current={channels.some(c => c.id === state.active)} disabled={!channels.length} onClick={() => select(channels[0].id)}>
        {community.name.slice(0, 2).toUpperCase()}
        {state.flags.communityUnread && unread > 0 && <b>{unread}</b>}
      </button>;
    })}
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
