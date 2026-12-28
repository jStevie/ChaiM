export type Role = "owner" | "moderator" | "member";
export type Feature =
  | "guests" | "registration" | "inviteRegistration" | "nickChanges" | "extraNicks" | "identification" | "recovery"
  | "communities" | "communityBar" | "communityUnread" | "createCommunity" | "joinCommunity"
  | "copyInvite" | "replaceInvite" | "commons" | "autoJoin" | "communityChannels" | "communityRoles" | "ban" | "restoreMember"
  | "standalone" | "joinCreate" | "guestCreate" | "guestModeration" | "registerChannels" | "history" | "listings"
  | "commands" | "uploads" | "gifs" | "reactions" | "replies" | "mentions" | "formatting" | "pins"
  | "friends" | "requests" | "direct" | "nicknameDMs" | "guestDMs"
  | "offline" | "dmFriends" | "groups" | "groupFriends" | "calls" | "camera" | "screen"
  | "displayNames" | "groupMembers" | "themes" | "alerts" | "emoji" | "search";
export type Flags = Record<Feature, boolean>;
export interface EntryOptions extends Pick<Flags, "guests" | "registration" | "inviteRegistration" | "recovery"> {
  version: string;
  setup: boolean;
  preset: string;
}
export interface Community {
  id: number;
  name: string;
  commons: boolean;
  role: Role;
  invite: string;
  description: string;
  listed: boolean;
}
export interface Discovery {
  id: number;
  name: string;
  description: string;
  members: number;
}
export interface Friend {
  id: number;
  name: string;
  display: string;
  accepted: boolean;
  outgoing: boolean;
}
export interface Person {
  id: number;
  username: string;
  display: string;
  bio: string;
  identified: boolean;
  primary_nickname: string | null;
  enforce_identification: boolean;
  staff?: boolean;
  guest?: boolean;
  presence: "online" | "idle" | "focus" | "dnd" | "invisible";
  status: string;
}
export interface Member extends Person {
  online: boolean;
  role: Role;
}
export interface Channel {
  id: number;
  name: string;
  direct: boolean;
  private_group: boolean;
  community_id: number | null;
  conversation_key: string;
  can_send: boolean;
  registered: boolean;
  keep_history: boolean;
  listed: boolean;
  created_by: number | null;
  role: Role;
  unread: number;
  mentions: number;
}
export interface DirectoryChannel {
  id: number;
  name: string;
}
export interface Message {
  id: number;
  author: number | null;
  display: string;
  body: string;
  created: string;
  edited: boolean;
  filename: string | null;
  mime: string | null;
  reactions: { emoji: keyof typeof reactions; count: number; mine: boolean }[];
  /** Set when replying; reply_display is null if the original is gone. */
  reply_to: number | null;
  reply_display: string | null;
  reply_body: string | null;
  mentioned: boolean;
  pinned: boolean;
}
export interface Pin {
  id: number;
  display: string;
  body: string;
  created: string;
  filename: string | null;
}
export const reactions = { like: "\u{1f44d}", love: "\u2764\ufe0f", laugh: "\u{1f602}", party: "\u{1f389}" };
export interface Snapshot {
  identity: string;
  version: string;
  admin: boolean;
  sections: string[];
  flags: Flags;
  communities: Community[];
  discoveries: Discovery[];
  friends: Friend[];
  bans: { community_id: number; id: number; name: string }[];
  me: Person;
  channels: Channel[];
  directory: DirectoryChannel[];
  active: number;
  members: Member[];
  messages: Message[];
  pins: Pin[];
}

export function channelTitle(channel: Channel) {
  return channel.direct || channel.private_group ? channel.name : `#${channel.name}`;
}

/** Scrolls to a loaded message and briefly highlights it. */
export function showMessage(id: number) {
  const element = document.getElementById(`message-${id}`);
  if (!element) return false;
  element.scrollIntoView({ block: "center" });
  element.classList.add("flash");
  setTimeout(() => element.classList.remove("flash"), 1600);
  return true;
}

export function canMessage(state: Snapshot, person: Person) {
  const { flags, me, friends } = state;
  if (!flags.direct || me.id === person.id) return false;
  if (flags.dmFriends) return flags.friends && friends.some(f => f.id === person.id && f.accepted);
  return me.identified && person.identified || flags.guests && flags.guestDMs && flags.nicknameDMs;
}

export class RequestError extends Error {
  constructor(message: string, readonly status: number) {
    super(message);
  }
}

export function errorMessage(error: unknown) {
  return error instanceof Error ? error.message : "Something went wrong. Try again.";
}

export async function api<T = boolean>(path: string, body?: object, method = body ? "POST" : "GET"): Promise<T> {
  const response = await fetch(`/api/${path}`, {
    method,
    headers: body && !(body instanceof FormData) ? { "Content-Type": "application/json" } : {},
    body: body instanceof FormData ? body : JSON.stringify(body),
  });
  if (!response.ok) {
    const message = response.headers.get("Content-Type")?.includes("application/json")
      ? (await response.json()).error
      : `Request failed (${response.status}).`;
    if (response.status === 503 && message.startsWith("Reconnecting")) {
      window.dispatchEvent(new Event("chaim:reconnecting"));
    }
    throw new RequestError(message, response.status);
  }
  return response.json();
}
