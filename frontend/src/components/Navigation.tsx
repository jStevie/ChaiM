import { useState } from "react";
import { Hash, MessagesSquare, Plus, Settings, SlidersHorizontal, X } from "lucide-react";
import { api, channelTitle, errorMessage, type Channel, type Snapshot } from "../lib/chat";
import { ActionForm, Avatar, Mark, Modal } from "./Common";
import { CommunityBar, CommunityEntry, CommunityHeading } from "./Communities";
import { Friends } from "./Friends";
import { GlobalSettings } from "./GlobalSettings";
import { Preferences } from "./Preferences";

export type Navigate = (channel: number) => void;

export function ChannelSidebar({ state, select, close, children, refresh }: {
  state: Snapshot; select: Navigate; close: () => void; children: React.ReactNode; refresh: () => Promise<void>;
}) {
  const [open, setOpen] = useState(false);
  const [directory, setDirectory] = useState(false);
  const [channelSettings, setChannelSettings] = useState<number>();
  const [error, setError] = useState("");
  const { flags, me } = state;
  const current = state.channels.find(c => c.id === state.active);
  const standalone = (c: Channel) => !c.community_id && !c.direct && !c.private_group;
  const showCommunities = flags.communities && me.identified;
  const mayCreate = flags.joinCreate && (me.identified || flags.guestCreate);
  const history = flags.history && current?.created_by === me.id && current.role === "owner";
  const listing = flags.listings && me.staff;
  async function action(run: () => Promise<void>) {
    setError("");
    try { await run(); } catch (cause) { setError(errorMessage(cause)); }
  }
  function item(c: Channel) {
    return <div key={c.id} className="channel-row">
      <button className="channel" aria-current={state.active === c.id} onClick={() => select(c.id)}>
        {c.direct || c.private_group ? <MessagesSquare /> : <Hash />}<span>{channelTitle(c)}</span>
        {c.unread > 0 && (!c.community_id || flags.communityUnread) && <b>{c.unread}</b>}
      </button>
      {standalone(c) && <button className="icon part" aria-label={`Part ${c.name}`} title={`Part ${c.name}`} onClick={() => action(async () => {
        await api("part", { channel: c.id });
        await refresh();
      })}><X /></button>}
    </div>;
  }
  async function join(name: string) {
    const id = await api<number>("join", { name });
    setOpen(false);
    setDirectory(false);
    select(id);
  }
  return <>
    {showCommunities && flags.communityBar && <CommunityBar state={state} select={select} />}
    <aside className="sidebar">
    <div className="bar"><Mark /><h2>ChaiM</h2>
      <button className="icon mobile" aria-label="Close navigation" onClick={close}><X /></button></div>
    <div className="channels">
      {error && <p className="error" role="alert">{error}</p>}
      {showCommunities && <CommunityEntry state={state} select={select} />}
      <Friends state={state} select={select} refresh={refresh} />
      {state.communities.map(community => <section key={community.id}>
        <CommunityHeading community={community} state={state} refresh={refresh} select={select} />
        {state.channels.filter(c => c.community_id === community.id).map(item)}
      </section>)}
      {flags.standalone && <>
        <div className="row"><h3>Your channels</h3>
          <button className="icon" aria-label={mayCreate ? "Join or create channel" : "Join channel"} onClick={() => setOpen(true)}><Plus /></button></div>
        {state.channels.filter(standalone).map(item)}
      </>}
      {(flags.direct || flags.groups && me.identified) && <h3>Private conversations</h3>}
      {state.channels.filter(c => c.direct || c.private_group).map(item)}
      {flags.standalone && flags.listings && <button className="link" onClick={() => setDirectory(true)}>Browse listed channels</button>}
      {directory && flags.standalone && flags.listings && <Modal title="Listed channels" close={() => setDirectory(false)}>
        {!state.directory.length && <p>No channels are listed right now.</p>}
        {state.directory.map(c => <div className="row" key={c.id}>
          <span>#{c.name}</span><button className="primary" onClick={() => action(() => join(c.name))}>Join</button>
        </div>)}
      </Modal>}
      {open && flags.standalone && <Modal title={mayCreate ? "Join or create a channel" : "Join a channel"} close={() => setOpen(false)}>
        <p>{mayCreate ? "Enter a channel name. If it doesn't exist, ChaiM creates it for you." : "Enter an existing channel name."}</p>
        <ActionForm label="Join channel" submit={async fields => join(String(fields.get("name") ?? ""))}>
          <label>Channel name<input name="name" placeholder="#general" required maxLength={41} /></label>
        </ActionForm>
      </Modal>}
      {current && standalone(current) && <div className="channel-controls">
        {current.role === "owner" && flags.registerChannels && !current.registered && me.identified && <button className="link" onClick={() => action(async () => {
          await api(`channels/${current.id}/register`, {});
          await refresh();
        })}>Register this channel</button>}
        {current.registered && (history || listing) &&
          <button className="link" onClick={() => setChannelSettings(current.id)}><Settings /> Channel settings</button>}
      </div>}
      {current && channelSettings === current.id && standalone(current) && (history || listing) &&
        <Modal title={`#${current.name} settings`} close={() => setChannelSettings(undefined)}>
        {history && <ActionForm label="Save history setting" submit={async fields => {
          await api(`channels/${current.id}/settings`, { keepHistory: fields.get("keepHistory") === "on" });
          await refresh();
          setChannelSettings(undefined);
        }}>
          <label className="choice"><input type="checkbox" name="keepHistory" defaultChecked={current.keep_history} />
            Keep message history when the channel is empty</label>
        </ActionForm>}
        {listing && <ActionForm label="Save listing setting" submit={async fields => {
          await api(`channels/${current.id}/settings`, { listed: fields.get("listed") === "on" });
          await refresh();
          setChannelSettings(undefined);
        }}>
          <label className="choice"><input type="checkbox" name="listed" defaultChecked={current.listed} />
            Show this channel in the public channel list</label>
        </ActionForm>}
        {!current.registered && <p>Register this channel first to retain its settings when empty.</p>}
      </Modal>}
    </div>
    {children}
  </aside></>;
}

export function MyProfile({ state, live, refresh }: { state: Snapshot; live: boolean; refresh: () => Promise<void> }) {
  const [open, setOpen] = useState(false);
  const [global, setGlobal] = useState(false);
  const { me, flags } = state;
  return <>
    {state.sections.length > 0 && <>
      <button className="link global-entry" onClick={() => setGlobal(true)}><SlidersHorizontal /> Global Settings</button>
      {global && <GlobalSettings key={state.sections.join(":")} state={state} refresh={refresh} close={() => setGlobal(false)} />}
    </>}
    <footer className="profile">
    <Avatar name={me.display} id={me.id} />
    <div><strong>{flags.displayNames ? me.display : me.username}</strong><small role="status">{live ? "Connected" : "Reconnecting..."}</small></div>
    <button className="icon" aria-label="My settings" onClick={() => setOpen(true)}><Settings /></button>
    {open && <Modal title="Nickname and account" close={() => setOpen(false)}>
      <p>{me.identified ? `Identified as ${me.primary_nickname ?? me.username}` : "Unidentified guest"}</p>
      {state.admin && <p>ChaiM Admin</p>}
      {!state.admin && state.sections.length > 0 && <p>Section Manager: {state.sections.join(", ")}</p>}
      {me.staff && <p>ChaiM Staff</p>}
      {me.identified && <ActionForm label="Save profile" submit={async fields => {
        await api("profile", { ...Object.fromEntries(fields),
          enforceIdentification: flags.identification ? fields.has("enforceIdentification") : undefined });
        await refresh();
        setOpen(false);
      }}>
        <label>Display name<input name="display" defaultValue={me.display} required maxLength={32} /></label>
        <label>About me<textarea name="bio" defaultValue={me.bio} maxLength={160} /></label>
        {flags.extraNicks && <label>Primary nickname<input name="primaryNickname" defaultValue={me.primary_nickname ?? me.username}
          required maxLength={24} pattern="[a-zA-Z0-9_]+" /></label>}
        {flags.identification && <label className="choice"><input type="checkbox" name="enforceIdentification"
          defaultChecked={me.enforce_identification} /> Require identification to use my registered nicknames</label>}
      </ActionForm>}
      {flags.nickChanges && <ActionForm label="Change nickname" submit={async fields => {
        await api("nick", Object.fromEntries(fields));
        await refresh();
      }}>
        <label>Current nickname<input name="nickname" defaultValue={me.username} required maxLength={24} /></label>
      </ActionForm>}
      {!me.identified && flags.registration && <ActionForm label="Register this nickname" submit={async fields => {
        await api("register-nick", { nickname: me.username, password: fields.get("password") });
        await refresh();
      }}>
        <p>Registration reserves this nickname for you. Choose a password so you can identify and recover it.</p>
        <label>Password<input name="password" type="password" minLength={10} maxLength={72} required
          autoComplete="new-password" /></label>
      </ActionForm>}
      {me.identified && flags.extraNicks && <ActionForm label="Register another nickname" submit={async fields => {
        await api("register-nick", Object.fromEntries(fields));
        await refresh();
      }}>
        <label>Nickname<input name="nickname" required maxLength={24} pattern="[a-zA-Z0-9_]+" /></label>
        <label>Password<input name="password" type="password" required autoComplete="current-password" /></label>
      </ActionForm>}
      {me.guest && <ActionForm label="Identify as a registered user" submit={async fields => {
        await api("identify", { nickname: fields.get("nickname"), password: fields.get("password") });
        await refresh();
      }}>
        <label>Registered nickname<input name="nickname" required maxLength={24} /></label>
        <label>Password<input name="password" type="password" required autoComplete="current-password" /></label>
      </ActionForm>}
      {(flags.themes || flags.alerts) && <Preferences user={state.identity} flags={flags} />}
      <ActionForm label="Leave ChaiM" submit={async () => {
        await api("logout", {});
        await refresh();
      }} />
    </Modal>}
  </footer></>;
}
