import { useCallback, useEffect, useState } from "react";
import { api, errorMessage, type Feature, type Flags, type Snapshot } from "../lib/chat";
import { ActionForm, Modal } from "./Common";

interface Switch {
  key: Feature;
  label: string;
  parent?: Feature;
}
interface Storage {
  primary: string;
  sqlite: boolean;
  busy: boolean;
  directory?: boolean;
  messages?: boolean;
  cacheUnavailable?: boolean;
  export?: string;
  exportStatus?: string;
  destinations?: string[];
  targets?: string[];
  backups?: string[];
  job?: { action: string; status: string; backup?: string };
}
interface Settings {
  version: string;
  admin: boolean;
  sections: string[];
  flags: Flags;
  switches: Record<string, Switch[]>;
  presets: Record<string, Partial<Flags>>;
  grants?: { name: string; sections: string[] | null; admin: boolean }[];
  audit?: { when: string; actor: string; action: string }[];
  invites?: { code: string; created: string; expires: string; used: boolean }[];
  storage?: Storage;
}
type Save = (path: string, changes: object) => Promise<void>;

function Features({ data, save }: { data: Settings; save: Save }) {
  const [draft, setDraft] = useState(data.flags);
  const [review, setReview] = useState(false);
  const items = Object.values(data.switches).flat();
  const changes = items.filter(({ key }) => draft[key] !== data.flags[key]);
  const endGuests = data.flags.guests && !draft.guests;
  function dependency(item: Switch, flags = draft): string | undefined {
    const parent = items.find(option => option.key === item.parent);
    if (parent) return flags[parent.key] ? dependency(parent, flags) : parent.label;
  }
  const affected = items.filter(item => draft[item.key] && data.flags[item.key] &&
    !!dependency(item) !== !!dependency(item, data.flags));
  const blocked = !draft.friends && ((draft.direct && draft.dmFriends) || (draft.groups && draft.groupFriends));
  if (review) return <section className="stack">
    <h2>Review live changes</h2>
    <p>These changes apply to everyone. Hidden conversations stay private and stored. Presets never change storage, grants or personal consent.</p>
    <ul>{changes.map(item => <li key={item.key}>{item.label}: <strong>{draft[item.key] ? "On" : "Off"}</strong>
      {dependency(item) && ` (inactive until "${dependency(item)}" is on)`}</li>)}</ul>
    {affected.length > 0 && <>
      <p>These switches stay on, but their availability changes:</p>
      <ul>{affected.map(item => <li key={item.key}>{item.label}: {dependency(item) ? "Inactive" : "Active"}</li>)}</ul>
    </>}
    {blocked && <p>Friends is off. Friends-only messaging or invitations will remain blocked.</p>}
    {data.flags.calls && !draft.calls && <p className="error">All active calls will end.</p>}
    {draft.communities && draft.commons && draft.autoJoin && !(data.flags.communities && data.flags.commons && data.flags.autoJoin) &&
      <p>Existing registered accounts will join Commons. Bans are preserved.</p>}
    <ActionForm label="Apply changes" submit={async fields => {
      await save("settings", { reviewed: true, endGuests: fields.has("endGuests"),
        changes: Object.fromEntries(changes.map(({ key }) => [key, draft[key]])) });
    }}>
      {endGuests && <label className="choice"><input name="endGuests" type="checkbox" required />
        End all guest sessions and calls immediately</label>}
    </ActionForm>
    <button className="link" onClick={() => setReview(false)}>Back to switches</button>
  </section>;
  return <section className="stack">
    <div>
      <h3>Editable presets</h3>
      <p>Choose a starting point for your sections, then adjust individual switches.</p>
      <div className="preset-row">{Object.entries(data.presets).map(([name, flags]) =>
        <button key={name} onClick={() => setDraft({ ...draft, ...flags })}>{name}</button>)}</div>
      <small>Classic: accounts and Communities. IRC: guest nicknames and top-level channels. Mixed: both.</small>
    </div>
    {data.sections.filter(section => data.switches[section]).map(section =>
      <details key={section} className="settings-group">
        <summary>{section}</summary>
        {data.switches[section].map(item => <div key={item.key}>
          <label className="choice"><input type="checkbox" checked={draft[item.key]}
            onChange={e => setDraft({ ...draft, [item.key]: e.target.checked })} /> {item.label}</label>
          {dependency(item) && <small>Inactive until "{dependency(item)}" is on.</small>}
        </div>)}
      </details>)}
    {draft.guests && !draft.standalone && <p className="error">Guests need top-level channels.</p>}
    {blocked &&
      <p>Friends is off. Friends-only messaging or invitations stay blocked until you change those requirements.</p>}
    <div className="row review-bar">
      <button className="link" onClick={() => setDraft(data.flags)}>Reset</button>
      <button className="primary" disabled={!changes.length} onClick={() => setReview(true)}>Review changes ({changes.length})</button>
    </div>
  </section>;
}

function Permissions({ data, save }: { data: Settings; save: Save }) {
  const [nickname, setNickname] = useState("");
  const grant = data.grants?.find(g => g.name === nickname.trim().toLowerCase());
  return <section className="stack">
    <h2>Section Managers</h2>
    <p>Only the ChaiM Operator can appoint or retire ChaiM Admins. Staff and Community or Channel roles do not grant Global Settings access.</p>
    {data.grants?.map(g => <div key={g.name} className="access-row">
      <strong>@{g.name}</strong> {g.admin ? "ChaiM Admin" : g.sections?.join(", ")}
      {!g.admin && <button className="link" onClick={() => setNickname(g.name)}>Edit</button>}
    </div>)}
    <label>Registered nickname<input value={nickname} onChange={e => setNickname(e.target.value)} required maxLength={24} /></label>
    {nickname.trim() && !grant?.admin && <ActionForm key={nickname} label="Save section access" submit={async fields => {
      await save("grants", { reviewed: true, nickname, sections: fields.getAll("section") });
    }}>
      {data.sections.map(section => <label key={section} className="choice">
        <input type="checkbox" name="section" value={section} defaultChecked={grant?.sections?.includes(section)} /> {section}</label>)}
      <p>Backup allows creating snapshots only. Switching and restoring are always Admin-only. Clear all sections to revoke access.</p>
      <label className="choice"><input type="checkbox" required /> Replace all section access for @{nickname}</label>
    </ActionForm>}
  </section>;
}

function recoveryPoint(name: string) {
  return `${name.slice(0, 4)}-${name.slice(4, 6)}-${name.slice(6, 8)} ${name.slice(9, 11)}:${name.slice(11, 13)}:${name.slice(13, 15)} UTC (${name.slice(17, 23)})`;
}

function Invites({ data, save }: { data: Settings; save: Save }) {
  return <section className="stack">
    <h2>Account invitations</h2>
    <p>Each new code can be used once and expires after seven days. It is needed only when the <strong>Require an account invitation to register</strong> switch is on.</p>
    <ActionForm label="Create account invitation" submit={() => save("account-invites", {})} />
    {data.invites?.length ? data.invites.map(invite => <div className="access-row" key={invite.code}>
      <strong>{invite.code}</strong> <button className="link" onClick={() => void navigator.clipboard.writeText(invite.code)}>Copy</button><br />
      <small>{invite.used ? "Used" : `Expires ${new Date(invite.expires).toLocaleDateString()}`}</small>
    </div>) : <p>No active account invitations.</p>}
  </section>;
}

function Databases({ data, storage, save, reload }: {
  data: Settings; storage: Storage; save: Save; reload: () => void;
}) {
  const [action, setAction] = useState<"switch" | "restore">("switch");
  const [point, setPoint] = useState(storage.backups?.[0] ?? "");
  const [target, setTarget] = useState("");
  const local = storage.primary === "SQLite";
  const targets = (storage.targets ?? []).filter(t => action === "restore" || t !== storage.primary);
  const apply = (action: string, options: object) => save("storage", { action, confirm: "APPLY", ...options });
  return <section className="stack">
    <div className="row"><h2>Main database: {storage.primary}</h2>
      <button className="link" onClick={reload}>Refresh status</button></div>
    <p>{local ? "Chat stays local even when export is offline." : "If PostgreSQL is offline, writes pause and drafts stay in this tab."}</p>
    {storage.job?.action && <div className="operation" role="status">
      <strong>{storage.job.action}: {storage.job.status}</strong>
      {storage.job.backup && <p>Snapshot: {recoveryPoint(storage.job.backup)}</p>}
    </div>}
    {storage.busy ? <p>Preparing the database. Other storage changes are on hold.</p> : <>
      {data.admin && !local && <div className="settings-group">
        <h3>Local SQLite</h3>
        <p>{storage.sqlite ? "Enabled" : "Off"}. Turning it off keeps previous stores on disk.</p>
        {storage.directory || storage.messages ? <p>Turn both caches off before disabling SQLite.</p> :
          <ActionForm label={storage.sqlite ? "Disable SQLite" : "Enable SQLite"}
            submit={() => apply("sqlite", { sqlite: !storage.sqlite })} />}
      </div>}
      {data.sections.includes("Cache") && <div className="settings-group">
        <h3>SQLite read cache</h3>
        {storage.cacheUnavailable && <p role="alert">Cache unavailable. Reading directly from PostgreSQL. Check private storage, then reapply.</p>}
        {local || !storage.sqlite ? <p>Requires PostgreSQL as the main database and SQLite enabled.</p> :
          <ActionForm label="Apply cache settings" submit={fields => apply("cache", {
            directory: fields.has("directory"), messages: fields.has("messages"),
          })}>
            <label className="choice"><input type="checkbox" name="directory" defaultChecked={storage.directory} /> Public channel directory</label>
            <label className="choice"><input type="checkbox" name="messages" defaultChecked={storage.messages} /> Recent messages</label>
            <small>Permissions and freshness are checked with PostgreSQL on each read. No offline access.</small>
          </ActionForm>}
      </div>}
      {data.sections.includes("Export") && <div className="settings-group">
        <h3>One-way export</h3>
        <p>{local ? storage.exportStatus : "Export requires a SQLite primary."}</p>
        {local && <ActionForm label="Apply export setting" submit={fields => apply("export", { target: fields.get("target") })}>
          <label>Destination<select name="target" defaultValue={storage.export}>
            <option value="">Paused</option>
            {storage.destinations?.map(name => <option key={name}>{name}</option>)}
          </select></label>
          <small>Choose a prepared connection to start or resume. Changes include deletions. This is not a backup.</small>
        </ActionForm>}
      </div>}
      {data.sections.includes("Backup") && <div className="settings-group">
        <h3>Backup</h3>
        <p>Save accounts, conversations, attachments and chat settings to the private backup folder on this host. No active sessions or installation permissions.</p>
        <ActionForm label="Create backup now" submit={() => apply("backup", {})} />
      </div>}
      {data.admin && <div className="settings-group">
        <h3>ChaiM Admin only</h3>
        <div className="preset-row">{(["switch", "restore"] as const).map(value =>
          <button key={value} aria-pressed={action === value} onClick={() => { setAction(value); setTarget(""); }}>
            {value === "switch" ? "Switch database" : "Restore backup"}</button>)}</div>
        {action === "restore" && (point ? <label>Recovery point<select value={point} onChange={e => setPoint(e.target.value)}>
          {storage.backups?.map(name => <option key={name} value={name}>{recoveryPoint(name)}</option>)}
        </select></label> : <p>Create a backup before restoring.</p>)}
        {targets.length ? <label>Separate destination<select value={target} onChange={e => setTarget(e.target.value)}>
          <option value="">Select a prepared database</option>
          {targets.map(name => <option key={name} value={name}>{name === "SQLite" ? "New SQLite file" : name}</option>)}
        </select></label> : <p>The Operator must configure a fresh PostgreSQL connection or enable SQLite first.</p>}
        {target && (action === "switch" || point) &&
          <ActionForm key={action + target + point} label={action === "restore" ? "Restore to separate store" : "Move and switch"}
            submit={fields => save("storage", { action, target, backup: action === "restore" ? point : undefined,
              password: fields.get("password"), confirm: fields.get("confirm") })}>
            <p>ChaiM will take a safety snapshot, verify {target}, pause writes for cutover and keep the old store. Calls end; caches and export turn off. Returning requires a new verified move.</p>
            {action === "restore" && <p className="error">Changes after {recoveryPoint(point)} will be absent from the restored chat. Everyone must sign in again. Current permissions stay in effect.</p>}
            <label>ChaiM Admin password<input required type="password" name="password" autoComplete="current-password" /></label>
            <label>Type {action.toUpperCase()} to confirm<input required name="confirm" pattern={action.toUpperCase()} autoComplete="off" /></label>
          </ActionForm>}
      </div>}
    </>}
  </section>;
}

export function GlobalSettings({ state, close, refresh }: {
  state: Snapshot; close: () => void; refresh: () => Promise<void>;
}) {
  const [data, setData] = useState<Settings>();
  const [tab, setTab] = useState("Features");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const load = useCallback(async () => {
    try {
      const value = await api<Settings>("settings");
      setData(value);
      setError("");
      if (!Object.keys(value.switches).length) setTab("Storage");
    } catch (cause) { setError(errorMessage(cause)); }
  }, []);
  useEffect(() => { void load(); }, [load]);
  useEffect(() => {
    if (!data?.storage?.busy) return;
    const timer = setInterval(() => void load(), 2000);
    return () => clearInterval(timer);
  }, [data?.storage?.busy, load]);
  const tabs = data ? [
    ...(Object.keys(data.switches).length ? ["Features"] : []),
    ...(data.admin ? ["Permissions"] : []),
    ...(data.invites ? ["Invites"] : []),
    ...(data.storage ? ["Storage"] : []),
    ...(data.admin ? ["Activity"] : []),
  ] : [];
  const save: Save = async (path, changes) => {
    await api(path, { ...changes, version: data?.version });
    setNotice(path === "storage" ? "Request accepted. Check storage status below." : "Changes applied.");
    await Promise.all([load(), refresh()]);
  };
  return <Modal title="Global Settings" close={close}>
    <div className="global-settings">
      <p>{state.admin ? "ChaiM Admin" : "Section Manager"} &middot; Changes affect this whole installation</p>
      {error && <p role="alert" className="error">{error} <button onClick={load}>Retry</button></p>}
      {data && <>
        <nav aria-label="Global sections">{tabs.map(name => <button key={name} aria-current={name === tab}
          onClick={() => { setTab(name); setNotice(""); }}>{name}</button>)}</nav>
        {notice && <p role="status">{notice}</p>}
        {state.version !== data.version && !data.storage?.busy && <p role="alert">
          Global Settings changed. <button className="link" onClick={load}>Reload settings</button></p>}
        {tab === "Features" && <Features key={data.version} data={data} save={save} />}
        {tab === "Permissions" && data.admin && <Permissions key={data.version} data={data} save={save} />}
        {tab === "Invites" && data.invites && <Invites key={data.version} data={data} save={save} />}
        {tab === "Storage" && data.storage &&
          <Databases key={data.version} data={data} storage={data.storage} save={save} reload={load} />}
        {tab === "Activity" && data.admin && <section className="stack">
          <h3>Recent changes</h3>
          {data.audit?.map((change, index) => <div key={index} className="access-row">
            <small>{new Date(change.when).toLocaleString()}</small><br />
            <strong>{change.actor}</strong> &middot; {change.action}
          </div>)}
        </section>}
      </>}
    </div>
  </Modal>;
}
