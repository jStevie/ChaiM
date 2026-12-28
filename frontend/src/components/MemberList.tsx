import { useState } from "react";
import { Crown, Shield, X } from "lucide-react";
import { api, type Snapshot, type Space } from "../lib/chat";
import { ActionForm, Avatar, Modal } from "./Common";

export function MemberList({ state, space, close, refresh }: {
  state: Snapshot; space?: Space; close: () => void; refresh: () => Promise<void>;
}) {
  const [selected, setSelected] = useState<number>();
  const person = state.members.find(m => m.id === selected);
  return <aside className="members">
    <div className="bar"><h2>Members <small>{state.members.length}</small></h2>
      <button className="icon" aria-label="Close members" onClick={close}><X /></button></div>
    <div className="people">
      {[true, false].map(online => {
        const members = state.members.filter(m => m.online === online);
        return members.length > 0 && <section key={String(online)}>
          <h3>{online ? "Online" : "Offline"} &middot; {members.length}</h3>
          {members.map(m => <button key={m.id} onClick={() => setSelected(m.id)}>
            <Avatar name={m.display} id={m.id} /><span>{m.display}</span>
            {m.role === "owner" && <Crown aria-label="Owner" />}
            {m.role === "moderator" && <Shield aria-label="Moderator" />}
          </button>)}
        </section>;
      })}
    </div>
    {person && <Modal title={person.display} close={() => setSelected(undefined)}>
      <p>@{person.username} &middot; {person.role}</p><p>{person.bio}</p>
      {space && person.id !== state.me.id && person.role !== "owner" &&
        (space.role === "owner" || (space.role === "moderator" && person.role === "member")) &&
        <ActionForm key={person.role} label="Apply role" submit={async fields => {
          await api(`spaces/${space.id}/role`, { user: person.id, role: fields.get("role") });
          await refresh();
          setSelected(undefined);
        }}>
          <label>Server role<select name="role" defaultValue={person.role}>
            <option value="member">Member</option>
            {space.role === "owner" && <option value="moderator">Moderator</option>}
            <option value="banned">Ban from this server</option>
          </select></label>
        </ActionForm>}
    </Modal>}
  </aside>;
}
