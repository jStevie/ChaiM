import { useState } from "react";
import { Users } from "lucide-react";
import { api, type Snapshot } from "../lib/chat";
import { ActionForm, Modal } from "./Common";
import type { Navigate } from "./Navigation";

export function Friends({ state, select, refresh }: {
  state: Snapshot; select: Navigate; refresh: () => Promise<void>;
}) {
  const [open, setOpen] = useState(false);
  const { me, flags, friends } = state;
  const showFriends = me.identified && flags.friends;
  const createGroup = me.identified && flags.groups && (!flags.groupFriends || flags.friends);
  const nickname = flags.nicknameDMs && (me.identified || flags.guestDMs);
  const message = flags.direct && !flags.dmFriends && (me.identified || nickname);
  if (!showFriends && !message && !createGroup) return null;
  const title = showFriends ? "Friends" : "New conversation";
  const incoming = friends.filter(f => !f.accepted && !f.outgoing).length;

  async function friend(action: string, nickname: string) {
    await api("friends", { action, nickname });
    await refresh();
  }
  async function start(path: string, data: object) {
    const id = await api<number>(path, data);
    setOpen(false);
    select(id);
  }
  return <>
    <button className="link" onClick={() => setOpen(true)}><Users /> {title}{incoming > 0 && ` (${incoming})`}</button>
    {open && <Modal title={title} close={() => setOpen(false)}>
      {showFriends && <>
        {flags.requests && <ActionForm label="Send friend request" submit={fields => friend("request", String(fields.get("nickname")))}>
          <label>Registered nickname<input name="nickname" required maxLength={24} /></label>
        </ActionForm>}
        {friends.map(f => <div className="friend" key={f.id}>
          <strong>{flags.displayNames ? f.display : f.name}</strong> <small>@{f.name}</small>
          {!f.accepted && <p>{f.outgoing ? "Request sent" : "Wants to be friends"}</p>}
          <div className="row">
            {!f.accepted && !f.outgoing && flags.requests &&
              <ActionForm label="Accept" submit={() => friend("accept", f.name)} />}
            {f.accepted && flags.direct && <ActionForm label="Message" submit={() => start("private", { account: f.name })} />}
            <ActionForm label={f.accepted ? "Remove friend" : f.outgoing ? "Cancel request" : "Decline"}
              submit={() => friend("remove", f.name)} />
          </div>
        </div>)}
      </>}
      {message && <ActionForm label="Open private chat" submit={fields => start("private", Object.fromEntries(fields))}>
        {me.identified ? <label>Registered account<input name="account" required maxLength={24} /></label>
          : <label>Current nickname<input name="nickname" required maxLength={24} /></label>}
      </ActionForm>}
      {message && nickname && me.identified && <ActionForm label="Message nickname" submit={fields => start("private", Object.fromEntries(fields))}>
        <label>Current nickname<input name="nickname" required maxLength={24} /></label>
      </ActionForm>}
      {createGroup && <ActionForm label="Create private group" submit={fields => {
        const members = flags.groupFriends ? fields.getAll("invite")
          : String(fields.get("names")).split(",").map(n => n.trim()).filter(Boolean);
        return start("groups", { name: fields.get("name"), members });
      }}>
        <label>Group name<input name="name" required maxLength={50} /></label>
        {flags.groupFriends ? <>
          <p>Choose 2-9 friends.</p>
          {friends.filter(f => f.accepted).map(f => <label key={f.id} className="choice">
            <input type="checkbox" name="invite" value={f.name} /> @{f.name}
          </label>)}
        </> : <label>2-9 registered nicknames, separated by commas<input name="names" required /></label>}
      </ActionForm>}
    </Modal>}
  </>;
}
