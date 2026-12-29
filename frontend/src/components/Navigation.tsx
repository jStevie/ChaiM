import { useState } from "react";
import { Hash, MessagesSquare, Plus, Settings, SlidersHorizontal, StickyNote, X } from "lucide-react";
import { api, channelTitle, errorMessage, type Channel, type Snapshot } from "../lib/chat";
import { ActionForm, Avatar, ContextMenu, Mark, Modal } from "./Common";
import { CommunityBar, CommunityEntry, CommunityHeading } from "./Communities";
import { Friends } from "./Friends";
import { GlobalSettings } from "./GlobalSettings";
import { Preferences } from "./Preferences";

export type Navigate = (channel: number) => void;

export function ChannelSidebar({ state, select, close, children, refresh, home, openHome }: {
  state: Snapshot; select: Navigate; close: () => void; children: React.ReactNode; refresh: () => Promise<void>;
  home: boolean; openHome: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [directory, setDirectory] = useState(false);
  const [channelSettings, setChannelSettings] = useState<number>();
  const [error, setError] = useState("");
  const [channelMenu, setChannelMenu] = useState<{ channel: Channel; x: number; y: number }>();
  const { flags, me } = state;
  const current = state.channels.find(c => c.id === state.active);
  const standalone = (c: Channel) => !c.community_id && !c.direct && !c.private_group;
  const showCommunities = flags.communities && me.identified;
  const mayCreate = flags.joinCreate && (me.identified || flags.guestCreate);
  const history = flags.history && current?.created_by === me.id && current.role === "owner";
  const listing = flags.listings && me.staff;
  const activeCommunity = !home && current?.community_id;
  const visibleCommunities = activeCommunity
    ? state.communities.filter(item => item.id === activeCommunity)
    : home ? [] : state.communities;
  async function action(run: () => Promise<void>) {
    setError("");
    try { await run(); } catch (cause) { setError(errorMessage(cause)); }
  }
  function item(c: Channel) {
    return <div key={c.id} className="channel-row" onContextMenu={event => {
      event.preventDefault();
      setChannelMenu({ channel: c, x: event.clientX, y: event.clientY });
    }}>
      <button className="channel" aria-current={state.active === c.id} onClick={() => select(c.id)}>
        {c.direct || c.private_group ? <MessagesSquare /> : <Hash />}<span>{channelTitle(c)}</span>
        {c.unread > 0 && (!c.community_id || flags.communityUnread) && <b>{c.unread}</b>}
        {flags.mentions && c.mentions > 0 && <b className="mention-count" aria-label={`${c.mentions} unread mentions`}>@{c.mentions}</b>}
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
    <CommunityBar state={state} select={select} home={home} openHome={openHome} refresh={refresh} />
    <aside className="sidebar">
    <div className="bar sidebar-title"><Mark /><div><h2>{home ? "Home" : current?.community_id
      ? state.communities.find(item => item.id === current.community_id)?.name : "ChaiM"}</h2>
      <small>{home ? "Friends and conversations" : current?.direct || current?.private_group ? "Private conversation" : "Channels"}</small></div>
      <button className="icon mobile" aria-label="Close navigation" onClick={close}><X /></button></div>
    <div className="channels">
      {error && <p className="error" role="alert">{error}</p>}
      {home && <>
        <button className="sidebar-home-row" onClick={async () => select(await api<number>("notes", {}))}>
          <StickyNote /><span>Saved Notes</span>
        </button>
        <Friends state={state} select={select} refresh={refresh} />
        <div className="sidebar-section-heading"><h3>Direct messages</h3></div>
        {state.channels.filter(c => c.direct || c.private_group).map(item)}
        {state.channels.filter(c => c.direct || c.private_group).length === 0 &&
          <p className="sidebar-empty">Use Friends or New conversation to start a private chat.</p>}
        {showCommunities && <CommunityEntry state={state} select={select} />}
        {flags.standalone && state.channels.some(standalone) && <>
          <div className="sidebar-section-heading"><h3>Recent channels</h3></div>
          {state.channels.filter(standalone).map(item)}
        </>}
      </>}
      {!home && !activeCommunity && <Friends state={state} select={select} refresh={refresh} />}
      {visibleCommunities.map(community => <section key={community.id}>
        <CommunityHeading community={community} state={state} refresh={refresh} select={select} />
        {state.channels.filter(c => c.community_id === community.id).map(item)}
      </section>)}
      {!home && flags.standalone && !activeCommunity && <>
        <div className="row"><h3>Your channels</h3>
          <button className="icon" aria-label={mayCreate ? "Join or create channel" : "Join channel"} onClick={() => setOpen(true)}><Plus /></button></div>
        {state.channels.filter(standalone).map(item)}
      </>}
      {!home && (flags.direct || flags.groups && me.identified) && !activeCommunity && <h3>Private conversations</h3>}
      {!home && !activeCommunity && state.channels.filter(c => c.direct || c.private_group).map(item)}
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
      {channelMenu && <ContextMenu x={channelMenu.x} y={channelMenu.y} close={() => setChannelMenu(undefined)} actions={[
        { label: `Open ${channelTitle(channelMenu.channel)}`, run: () => select(channelMenu.channel.id) },
        { label: "Copy channel name", run: () => { void navigator.clipboard.writeText(channelMenu.channel.name); } },
        { label: "Part channel", disabled: !standalone(channelMenu.channel), run: () => {
          void action(async () => {
            await api("part", { channel: channelMenu.channel.id });
            await refresh();
          });
        } },
      ]} />}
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
  const [settingsTab, setSettingsTab] = useState("User");
  const [notice, setNotice] = useState("");
  const { me, flags } = state;
  return <>
    {state.sections.length > 0 && <>
      <button className="link global-entry" onClick={() => setGlobal(true)}><SlidersHorizontal /> Global Settings</button>
      {global && <GlobalSettings key={state.sections.join(":")} state={state} refresh={refresh} close={() => setGlobal(false)} />}
    </>}
    <footer className="profile">
    <Avatar name={me.display} id={me.id} />
    <div><strong>{flags.displayNames ? me.display : me.username}</strong>
      <small role="status">{live ? me.status || `Connected · ${me.presence}` : "Reconnecting..."}</small></div>
    <button className="icon" aria-label="My settings" onClick={() => setOpen(true)}><Settings /></button>
    {open && <Modal title="My settings" close={() => setOpen(false)}>
      <p>{me.identified ? `Identified as ${me.primary_nickname ?? me.username}` : "Unidentified guest"}</p>
      {state.admin && <p>ChaiM Admin</p>}
      {!state.admin && state.sections.length > 0 && <p>Section Manager: {state.sections.join(", ")}</p>}
      {me.staff && <p>ChaiM Staff</p>}
      <div className="personal-settings-layout">
        <nav className="settings-tabs" aria-label="Personal settings">
          {["User", "Client", "Bots", "Feedback", "Advanced"].map(tab =>
            <button key={tab} aria-current={settingsTab === tab} onClick={() => setSettingsTab(tab)}>{tab}</button>)}
        </nav>
        <div className="personal-settings-page">
      {settingsTab === "User" && <>
      {me.identified && <ActionForm label="Save profile" submit={async fields => {
        await api("profile", { ...Object.fromEntries(fields),
          enforceIdentification: flags.identification ? fields.has("enforceIdentification") : undefined });
        await refresh();
        setOpen(false);
      }}>
        <label>Display name<input name="display" defaultValue={me.display} required maxLength={32} /></label>
        <label>About me<textarea name="bio" defaultValue={me.bio} maxLength={160} /></label>
        <label>Presence<select name="presence" defaultValue={me.presence}>
          <option value="online">Online</option><option value="idle">Idle</option><option value="focus">Focus</option>
          <option value="dnd">Do not disturb</option><option value="invisible">Invisible</option>
        </select></label>
        <label>Custom status<input name="status" defaultValue={me.status} maxLength={80} /></label>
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
      <ActionForm label="Leave ChaiM" submit={async () => {
        await api("logout", {});
        await refresh();
      }} />
      </>}
      {settingsTab === "Client" && <>
        <h2>Appearance and notifications</h2>
        <Preferences user={state.identity} flags={flags} />
      </>}
      {settingsTab === "Bots" && <section className="stack">
        <h2>My Bots</h2>
        <p>Bot accounts, tokens and management are not implemented yet. This area is tracked in the full parity plan and is intentionally not presented as working.</p>
      </section>}
      {settingsTab === "Feedback" && <section className="stack">
        <h2>Feedback</h2>
        <p>Describe what happened, what you expected and the browser or device you used. Do not include passwords or private database settings.</p>
        <a className="button primary" target="_blank" rel="noopener noreferrer"
          href="https://github.com/jStevie/chaim/issues/new/choose">Open the ChaiM issue tracker</a>
      </section>}
      {settingsTab === "Advanced" && <section className="stack">
        <h2>Advanced</h2>
        {notice && <p role="status">{notice}</p>}
        <button onClick={async () => {
          await navigator.clipboard.writeText(String(me.id));
          setNotice("Account ID copied.");
        }}>Copy account ID</button>
        <button onClick={() => {
          localStorage.removeItem(`compact:${state.identity}`);
          localStorage.removeItem(`theme:${state.identity}`);
          localStorage.removeItem(`alerts:${state.identity}`);
          delete document.documentElement.dataset.compact;
          setNotice("Local client preferences reset. Reload to apply the reset.");
        }}>Reset local client preferences</button>
        <a className="button" target="_blank" rel="noopener noreferrer" href="https://github.com/jStevie/chaim">View ChaiM source</a>
      </section>}
        </div>
      </div>
    </Modal>}
  </footer></>;
}
