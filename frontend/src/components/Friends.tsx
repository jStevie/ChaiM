import { useState } from "react";
import { Check, UserPlus, X } from "lucide-react";
import { api, errorMessage, type Friend } from "../lib/chat";
import { ActionForm, Modal } from "./Common";
import type { Navigate } from "./Navigation";

export function Friends({ friends, select, refresh }: {
  friends: Friend[]; select: Navigate; refresh: () => Promise<void>;
}) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const incoming = friends.filter(f => f.status === "received").length;
  async function respond(username: string, action: string) {
    setError("");
    try {
      await api("friends", { username, action });
      await refresh();
    } catch (cause) {
      setError(errorMessage(cause));
    }
  }
  return <>
    <button className="channel" onClick={() => setOpen(true)}><UserPlus /><span>Friends</span>
      {incoming > 0 && <b>{incoming}</b>}</button>
    <h3>Private chats</h3>
    {open && <Modal title="Friends" close={() => setOpen(false)}>
      <ActionForm label="Send friend request" submit={async fields => {
        await api("friends", { username: fields.get("username"), action: "request" });
        await refresh();
      }}>
        <label>Friend's username<input name="username" placeholder="username" required /></label>
      </ActionForm>
      {error && <p className="error" role="alert">{error}</p>}
      <ActionForm label="Open private chat" submit={async fields => {
        const users = fields.getAll("friends").map(Number);
        const id = await api<number>("conversations", { users, name: fields.get("name") });
        setOpen(false);
        select(id);
      }}>
        {friends.map(f => <div className="row" key={f.id}>
          <label className="choice">
            {f.status === "friend" && <input type="checkbox" value={f.id} name="friends" />}
            @{f.username}
          </label>
          <div>
            {f.status === "sent" && <small>Sent</small>}
            {f.status === "received" && <button type="button" className="icon" aria-label={`Accept ${f.username}`}
              onClick={() => respond(f.username, "accept")}><Check /></button>}
            <button type="button" className="icon" aria-label={`Remove ${f.username}`} onClick={() => respond(f.username, "remove")}><X /></button>
          </div>
        </div>)}
        <label>Group name<input name="name" maxLength={40} placeholder="Only for groups" /></label>
        <small>Select one friend for a direct chat, or 2-9 for a group. Removing friends doesn't erase existing chats.</small>
      </ActionForm>
    </Modal>}
  </>;
}
