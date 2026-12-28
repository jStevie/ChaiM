import { useState } from "react";
import { Check, Copy, Hash, MessagesSquare, Plus, Settings, X } from "lucide-react";
import { Friends } from "./Friends";
import { Preferences } from "./Preferences";
import { api, type Channel, type Snapshot, type Space } from "../lib/chat";
import { ActionForm, Avatar, Mark, Modal } from "./Common";

export type Navigate = (channel: number) => void;

export function ServerSidebar({ state, space, select }: { state: Snapshot; space?: Space; select: Navigate }) {
  const [open, setOpen] = useState(false);
  return <nav className="rail" aria-label="Servers">
    <div className="logo" title="ChaiM"><Mark /></div>
    {state.spaces.map(item => {
      const channels = state.channels.filter(c => c.space === item.id);
      return <button key={item.id} aria-label={item.name} aria-current={item.id === space?.id} disabled={!channels.length}
        title={item.name} onClick={() => select(channels[0].id)}>
        {item.name.split(/\s+/).slice(0, 2).map(w => w[0]).join("").toUpperCase()}
        {channels.some(c => c.unread > 0) && <span className="dot" />}
      </button>;
    })}
    <button aria-label="Create or join a server" title="Create or join a server" onClick={() => setOpen(true)}><Plus /></button>
    {open && <Modal title="Create or join a server" close={() => setOpen(false)}>
      <ActionForm label="Create server" submit={async fields => {
        select(await api<number>("spaces", Object.fromEntries(fields)));
        setOpen(false);
      }}><label>Server name<input name="name" maxLength={40} required /></label></ActionForm>
      <hr />
      <ActionForm label="Join server" submit={async fields => {
        select(await api<number>("join", Object.fromEntries(fields)));
        setOpen(false);
      }}><label>Invite code<input name="invite" required /></label></ActionForm>
    </Modal>}
  </nav>;
}

export function ChannelSidebar({ state, space, select, close, children, refresh }: {
  state: Snapshot; space?: Space; select: Navigate; close: () => void; children: React.ReactNode; refresh: () => Promise<void>;
}) {
  const [open, setOpen] = useState(false);
  const [copy, setCopy] = useState("");
  const [admin, setAdmin] = useState(false);
  async function invite() {
    try {
      await navigator.clipboard.writeText(space!.invite);
      setCopy("Invite copied");
    } catch {
      setCopy(space!.invite);
    }
  }
  function item(c: Channel) {
    return <button key={c.id} aria-current={state.active === c.id} className="channel" onClick={() => select(c.id)}>
      {c.space ? <Hash /> : <MessagesSquare />}<span>{c.name}</span>{c.unread > 0 && <b>{c.unread}</b>}
    </button>;
  }
  return <aside className="sidebar">
    <div className="bar"><h2>{space?.name ?? "Conversations"}</h2>
      <button className="icon mobile" aria-label="Close navigation" onClick={close}><X /></button></div>
    <div className="channels">
      {space && <>
        <div className="row"><h3>Channels</h3>
          {space.invite && <button className="icon" aria-label="New channel" onClick={() => setOpen(true)}><Plus /></button>}</div>
        {state.channels.filter(c => c.space === space.id).map(item)}
        {space.invite && space.id !== 1 && <>
          <button className="link" onClick={invite}>{copy ? <Check /> : <Copy />} Copy invite code</button>
          {copy && <small role="status">{copy}</small>}
        </>}
        {space.role === "owner" && <>
          <button className="link" onClick={() => setAdmin(true)}><Settings /> Server settings</button>
          {admin && <Modal title="Server settings" close={() => setAdmin(false)}>
            <p>Select a name in Members to appoint a moderator or ban someone.</p>
            {space.id !== 1 && <ActionForm label="Replace invite code" submit={async () => {
              await api(`spaces/${space.id}/invite`, {});
              setCopy("");
              await refresh();
              setAdmin(false);
            }}><small>The current code will stop working. Members keep access.</small></ActionForm>}
            <hr />
            <h3>Banned members</h3>
            {!space.banned.length && <p>Nobody is banned.</p>}
            {space.banned.map(person => <ActionForm key={person.id} label={`Restore @${person.username}`} submit={async () => {
              await api(`spaces/${space.id}/role`, { user: person.id, role: "member" });
              await refresh();
            }} />)}
          </Modal>}
        </>}
        {open && <Modal title="New channel" close={() => setOpen(false)}>
          <ActionForm label="Create channel" submit={async fields => {
            select(await api<number>(`spaces/${space.id}/channels`, Object.fromEntries(fields)));
            setOpen(false);
          }}><label>Channel name<input name="name" required maxLength={40} /></label></ActionForm>
        </Modal>}
      </>}
      <hr />
      <Friends friends={state.friends} select={select} refresh={refresh} />
      {state.channels.filter(c => !c.space).map(item)}
    </div>
    {children}
  </aside>;
}

export function MyProfile({ state, live, refresh }: { state: Snapshot; live: boolean; refresh: () => Promise<void> }) {
  const [open, setOpen] = useState(false);
  const { me } = state;
  return <footer className="profile">
    <Avatar name={me.display} id={me.id} />
    <div><strong>{me.display}</strong><small role="status">{live ? "Connected" : "Reconnecting..."}</small></div>
    <button className="icon" aria-label="My settings" onClick={() => setOpen(true)}><Settings /></button>
    {open && <Modal title="My settings" close={() => setOpen(false)}>
      <p>@{me.username}</p>
      <ActionForm label="Save profile" submit={async fields => {
        await api("profile", Object.fromEntries(fields));
        await refresh();
        setOpen(false);
      }}>
        <label>Display name<input name="display" defaultValue={me.display} required maxLength={32} /></label>
        <label>About me<textarea name="bio" defaultValue={me.bio} maxLength={160} /></label>
      </ActionForm>
      <Preferences user={me.id} />
      <ActionForm label="Sign out" submit={async () => { await api("logout", {}); await refresh(); }} />
    </Modal>}
  </footer>;
}
