export interface Person {
  id: number;
  username: string;
  display: string;
  bio: string;
}

export type Role = "owner" | "moderator" | "member";
export interface Member extends Person {
  online: boolean;
  role: Role;
}
export interface Space {
  id: number;
  name: string;
  invite: string;
  role: Role;
}
export interface Channel {
  id: number;
  name: string;
  space: number | null;
  unread: number;
}
export interface Message {
  id: number;
  author: number;
  display: string;
  body: string;
  created: string;
  edited: boolean;
}
export interface Snapshot {
  me: Person;
  spaces: Space[];
  channels: Channel[];
  active: number;
  members: Member[];
  messages: Message[];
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
    headers: body ? { "Content-Type": "application/json" } : {},
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!response.ok) {
    const message = response.headers.get("Content-Type")?.includes("application/json")
      ? (await response.json()).error
      : `Request failed (${response.status}).`;
    throw new RequestError(message, response.status);
  }
  return response.json();
}
