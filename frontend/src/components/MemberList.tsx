import { useState } from "react";
import { Shield, X } from "lucide-react";
import { api, canMessage, errorMessage, type Member, type Snapshot } from "../lib/chat";
import { ActionForm, Avatar, ContextMenu, Modal } from "./Common";
import type { Navigate } from "./Navigation";

export function MemberList({ state, close, refresh, select }: {
  state: Snapshot; close: () => void; refresh: () => Promise<void>; select: Navigate;
}) {
  const [selected, setSelected] = useState<number>();
  const [menu, setMenu] = useState<{ member: Member; x: number; y: number }>();
  const [menuError, setMenuError] = useState("");
  const person = state.members.find(m => m.id === selected);
  const { flags, me } = state;
  const channel = state.channels.find(c => c.id === state.active);
  const scope = channel?.community_id ? "Community" : "Channel";
  const mayModerate = channel && !channel.community_id && !channel.private_group && !channel.direct &&
    (channel.role === "owner" || me.staff);
  const title = (member: Member) => flags.displayNames ? member.display : member.username;
  async function runMenu(action: () => Promise<unknown>) {
    setMenuError("");
    try { await action(); } catch (cause) { setMenuError(errorMessage(cause)); }
  }
  function item(member: Member) {
    return <button key={member.id} onClick={() => setSelected(member.id)}
      onContextMenu={event => {
        event.preventDefault();
        setMenu({ member, x: event.clientX, y: event.clientY });
      }}>
      <Avatar name={title(member)} id={member.id} /><span>{title(member)}</span>
      {member.status && <small>{member.status}</small>}
      {member.role === "owner" && <strong aria-label={`${scope} Owner`}>Owner</strong>}
      {member.role === "moderator" && <Shield aria-label={`${scope} Moderator`} />}
    </button>;
  }
  async function changeRole(role: string) {
    await api(`communities/${channel?.community_id}/role`, { user: selected, role });
    await refresh();
    setSelected(undefined);
  }
  return <aside className="members">
    <div className="bar"><h2>{flags.groupMembers ? "Members" : "Here now"} <small>{state.members.length}</small></h2>
      <button className="icon" aria-label="Close members" onClick={close}><X /></button></div>
    <div className="people">
      {menuError && <p className="error" role="alert">{menuError}</p>}
      {flags.groupMembers ? <>
        <h3>Online</h3>{state.members.filter(m => m.online).map(item)}
        <h3>Offline</h3>{state.members.filter(m => !m.online).map(item)}
      </> : state.members.map(item)}
    </div>
    {menu && <ContextMenu x={menu.x} y={menu.y} close={() => setMenu(undefined)} actions={[
      { label: `View ${title(menu.member)}`, run: () => setSelected(menu.member.id) },
      { label: "Copy nickname", run: () => { void navigator.clipboard.writeText(menu.member.username); } },
      { label: "Private message", disabled: !canMessage(state, menu.member), run: () => {
        void runMenu(() => api<number>("private", menu.member.identified && me.identified
          ? { account: menu.member.primary_nickname }
          : { nickname: menu.member.username }).then(select));
      } },
      { label: "Send friend request", disabled: !flags.friends || !flags.requests || !me.identified ||
        !menu.member.identified || menu.member.id === me.id || state.friends.some(f => f.id === menu.member.id), run: () => {
          void runMenu(() => api("friends", { nickname: menu.member.primary_nickname, action: "request" }).then(refresh));
        } },
    ]} />}
    {person && <Modal title={title(person)} close={() => setSelected(undefined)}>
      <p>{person.identified
        ? `Identified as ${person.primary_nickname ?? person.username}`
        : "Unidentified"}</p>
      {person.display !== person.username && <p>Display name: {person.display}</p>}
      <p>{person.role === "member" ? "Member" : `${scope} ${person.role === "owner" ? "Owner" : "Moderator"}`} {person.online ? "· online" : "· away"}</p>
      {person.status && <p className="member-status">{person.status}</p>}
      {person.bio && <p>{person.bio}</p>}
      {canMessage(state, person) && <ActionForm label="Private message" submit={async () => {
        const channel = await api<number>("private", person.identified && me.identified
          ? { account: person.primary_nickname } : { nickname: person.username });
        setSelected(undefined);
        select(channel);
      }} />}
      {flags.friends && flags.requests && me.identified && person.identified && me.id !== person.id &&
        !state.friends.some(f => f.id === person.id) && <ActionForm label="Send friend request" submit={async () => {
          await api("friends", { nickname: person.primary_nickname, action: "request" });
          await refresh();
        }} />}
      {channel?.community_id && person.id !== me.id && person.role !== "owner" && <>
        {flags.communityRoles && channel.role === "owner" &&
          <ActionForm label={person.role === "moderator" ? "Remove Community Moderator" : "Make Community Moderator"}
            submit={() => changeRole(person.role === "moderator" ? "member" : "moderator")} />}
        {flags.ban && (channel.role === "owner" || channel.role === "moderator" && person.role === "member") &&
          <ActionForm label="Ban from Community" submit={() => changeRole("banned")}>
            <label className="choice"><input type="checkbox" required /> Remove access to this Community and its calls</label>
          </ActionForm>}
      </>}
      {mayModerate && person.id !== me.id && person.role !== "owner" && (person.identified || flags.guestModeration) &&
        <ActionForm key={person.role} label="Set channel role" submit={async fields => {
          await api(`channels/${state.active}/role`, { user: person.id, role: fields.get("role") });
          await refresh();
          setSelected(undefined);
        }}>
          <label>Role<select name="role" defaultValue={person.role}>
            <option value="member">Member</option>
            <option value="moderator">Moderator</option>
          </select></label>
          {!person.identified && person.role === "moderator" &&
            <small>This guest moderator role ends when their guest session expires.</small>}
        </ActionForm>}
    </Modal>}
  </aside>;
}
