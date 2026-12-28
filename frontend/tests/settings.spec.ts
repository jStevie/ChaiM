import { execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { join, resolve } from "node:path";
import { expect, test, type Page } from "@playwright/test";
import type { Flags, Snapshot } from "../src/lib/chat";

const baseURL = process.env.CHAIM_TEST_URL;
const password = process.env.CHAIM_TEST_PASSWORD;
const suffix = randomBytes(4).toString("hex");
const memberName = `member_${suffix}`;
const otherName = `other_${suffix}`;
let admin: Page, member: Page, other: Page;

function isolated(...args: string[]) {
  return execFileSync("docker", ["compose", "--env-file", ".env.example", "-p", "chaim-check",
    "-f", join("infrastructure", "compose.yml"), "-f", join("infrastructure", "compose.test.yml"), ...args],
  { cwd: resolve(".."), encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] }).trim();
}

async function post<T = boolean>(user: Page, path: string, data: object): Promise<T> {
  const response = await user.request.post(`/api/${path}`, { data });
  expect(response.status(), `${path}: ${response.ok() ? "OK" : await response.text()}`).toBe(200);
  return response.json();
}
async function snapshot(user: Page, id = 0): Promise<Snapshot> {
  const response = await user.request.get(`/api/state?channel=${id}`);
  expect(response.ok()).toBeTruthy();
  return response.json();
}
async function settings() {
  const response = await admin.request.get("/api/settings");
  expect(response.ok()).toBeTruthy();
  return response.json();
}
async function apply(changes: Partial<Flags> | "Classic" | "Mixed" | "IRC") {
  const current = await settings();
  await post(admin, "settings", { version: current.version, changes: typeof changes === "string" ? current.presets[changes] : changes,
    reviewed: true, endGuests: true });
}
async function storage(action: string, fields: object) {
  await post(admin, "storage", { action, version: (await settings()).version, confirm: "APPLY", ...fields });
  await expect.poll(async () => (await settings()).storage.busy, { timeout: 20000 }).toBeFalsy();
}

test.describe.configure({ mode: "serial", timeout: 90000 });
test.beforeAll(async ({ browser }) => {
  if (baseURL !== "http://127.0.0.1:33210" || !password) throw new Error("Use the disposable chaim-check project and a test-only password.");
  admin = await browser.newPage({ baseURL });
  member = await browser.newPage({ baseURL, viewport: { width: 390, height: 844 } });
  other = await browser.newPage({ baseURL });
  const options = await (await admin.request.get("/api/options")).json();
  if (options.setup) {
    const code = isolated("exec", "-T", "app", "/chaim", "authorize");
    await post(admin, "setup", { code, reviewed: true, nickname: "check_admin", password });
  } else {
    await post(admin, "login", { nickname: "check_admin", password });
  }
  await apply("Classic");
  await admin.goto("/");
  await member.goto("/");
  await member.getByRole("button", { name: "Create an account" }).click();
  await member.getByLabel("Nickname").fill(memberName);
  await member.getByLabel("Password").fill(randomBytes(16).toString("hex"));
  await member.getByRole("button", { name: "Create account" }).click();
  await expect(member.getByRole("heading", { name: "#general", exact: true })).toBeVisible();
  await post(other, "register", { nickname: otherName, password: randomBytes(16).toString("hex") });
});
test.afterAll(async () => { await Promise.all([admin?.close(), member?.close(), other?.close()]); });

test("Classic, live section grants, stale saves and mobile navigation", async () => {
  expect((await member.request.get("/api/settings")).status()).toBe(403);
  expect((await member.request.post("/api/guest", { data: { nickname: "blocked" } })).status()).toBe(403);
  expect((await member.request.post("/api/join", { data: { name: "general" } })).status()).toBe(403);
  expect(await member.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy();
  await member.getByLabel("Open navigation").click();
  await expect(member.getByRole("navigation", { name: "Communities" })).toBeVisible();
  await admin.getByRole("button", { name: "Global Settings" }).click();
  const dialog = admin.getByRole("dialog");
  await dialog.getByRole("button", { name: "Permissions" }).click();
  await dialog.getByLabel("Registered nickname").fill(memberName);
  await dialog.getByLabel("Appearance").check();
  await dialog.getByLabel(/Replace all section access/).check();
  await dialog.getByRole("button", { name: "Save section access" }).click();
  await member.getByRole("button", { name: "Global Settings" }).click();
  const delegated = member.getByRole("dialog");
  await expect(delegated.getByText("Appearance", { exact: true })).toBeVisible();
  await expect(delegated.getByRole("button", { name: "Permissions" })).toHaveCount(0);
  const own = await (await member.request.get("/api/settings")).json();
  expect(Object.keys(own.switches)).toEqual(["Appearance"]);
  expect(own.presets.IRC.guests).toBeUndefined();
  expect((await member.request.post("/api/settings", { data: { reviewed: true, version: own.version, changes: { guests: true } } })).status()).toBe(403);
  await apply({ emoji: false });
  expect((await member.request.post("/api/settings", { data: { reviewed: true, version: own.version, changes: { emoji: true } } })).status()).toBe(409);
  await delegated.getByRole("button", { name: "Reload settings" }).click();
  await expect(delegated.getByRole("button", { name: "Reload settings" })).toHaveCount(0);
  await delegated.getByText("Appearance", { exact: true }).click();
  await expect(delegated.getByLabel("Emoji picker")).not.toBeChecked();
  await delegated.getByLabel("Search loaded messages").uncheck();
  await delegated.getByRole("button", { name: "Review changes (1)" }).click();
  await delegated.getByRole("button", { name: "Apply changes" }).click();
  await expect(delegated.getByText("Changes applied.")).toBeVisible();
  await expect(admin.getByLabel("Find messages")).toHaveCount(0);
  await post(admin, "grants", { nickname: memberName, version: (await settings()).version, sections: ["Backup"], reviewed: true });
  await expect(delegated.getByRole("button", { name: "Create backup now" })).toBeVisible();
  await expect(delegated.getByRole("button", { name: "Restore backup" })).toHaveCount(0);
  expect((await member.request.post("/api/storage", { data: { version: (await settings()).version, action: "restore" } })).status()).toBe(403);
  await post(admin, "grants", { nickname: memberName, version: (await settings()).version, sections: [], reviewed: true });
  await expect(delegated).toHaveCount(0);
  await dialog.getByLabel("Close", { exact: true }).click();
  await member.getByLabel("Close navigation").click();
  await expect(member.getByLabel("Emoji")).toHaveCount(0);
  await admin.getByLabel("My settings").click();
  await admin.getByLabel("Theme on this device").selectOption("dark");
  await expect(admin.locator("html")).toHaveAttribute("data-theme", "dark");
  await admin.getByRole("dialog").getByLabel("Close", { exact: true }).click();
});

test("Community invitations, bans, friends-only rules and hidden private files", async () => {
  const room = await post<number>(admin, "communities", { name: "Test Community" });
  const current = await snapshot(admin, room);
  const community = current.communities.find(c => c.name === "Test Community")!;
  await post(admin, `communities/${community.id}/invite`, {});
  expect((await member.request.post("/api/communities/join", { data: { invite: community.invite } })).ok()).toBeFalsy();
  const invite = (await snapshot(admin)).communities.find(c => c.id === community.id)!.invite;
  await post(member, "communities/join", { invite });
  const user = (await snapshot(member)).me.id;
  await post(admin, `communities/${community.id}/role`, { user, role: "moderator" });
  await post(member, `communities/${community.id}/channels`, { name: "members" });
  expect((await member.request.get("/api/settings")).status()).toBe(403);
  await post(admin, `communities/${community.id}/role`, { user, role: "banned" });
  expect((await member.request.post("/api/communities/join", { data: { invite } })).ok()).toBeFalsy();
  expect((await member.request.post(`/api/channels/${room}/messages`, { data: { body: "denied" } })).ok()).toBeFalsy();
  await post(admin, `communities/${community.id}/role`, { user, role: "member" });
  await post(member, `channels/${room}/messages`, { body: "restored" });
  expect((await admin.request.post("/api/private", { data: { account: memberName } })).ok()).toBeFalsy();
  await admin.getByRole("button", { name: "Friends" }).click();
  await admin.getByRole("dialog").getByLabel("Registered nickname").fill(memberName);
  await admin.getByRole("button", { name: "Send friend request" }).click();
  await expect(admin.getByText("Request sent")).toBeVisible();
  await post(member, "friends", { nickname: "check_admin", action: "accept" });
  await expect(admin.getByRole("button", { name: "Message", exact: true })).toBeVisible();
  await admin.getByRole("dialog").getByLabel("Close", { exact: true }).click();
  const dm = await post<number>(admin, "private", { account: memberName });
  const response = await admin.request.post(`/api/channels/${dm}/messages`, { multipart: {
    file: { name: "private.bin", mimeType: "application/octet-stream", buffer: Buffer.from([1, 0, 255]) },
  } });
  expect(response.ok()).toBeTruthy();
  const message = await response.json();
  const file = `/api/files/${message}`;
  expect((await other.request.get(file)).status()).toBe(404);
  await admin.locator(".sidebar").getByRole("button", { name: memberName, exact: true }).click();
  await expect(admin.getByRole("log")).toContainText("private.bin");
  await admin.getByLabel("Join call").click();
  await expect(admin.getByLabel("Microphone", { exact: true })).toBeVisible({ timeout: 15000 });
  await post(member, "friends", { nickname: "check_admin", action: "remove" });
  await expect(admin.getByText(/private history is read-only/)).toBeVisible();
  await expect(admin.getByLabel("Channel call")).toHaveCount(0);
  await expect(admin.getByLabel("Edit message")).toHaveCount(0);
  await expect(admin.getByLabel("React", { exact: true })).toHaveCount(0);
  expect((await admin.request.get(file)).ok()).toBeTruthy();
  expect((await admin.request.post(`/api/channels/${dm}/messages`, { data: { body: "denied" } })).status()).toBe(400);
  expect((await admin.request.patch(`/api/messages/${message}`, { data: { body: "denied" } })).status()).toBe(404);
  expect((await admin.request.delete(`/api/messages/${message}`)).status()).toBe(404);
  expect((await admin.request.post(`/api/messages/${message}/react`, { data: { emoji: "like", add: true } })).status()).toBe(404);
  expect((await admin.request.post(`/api/channels/${dm}/call`, { data: {} })).status()).toBe(404);
  await post(admin, "friends", { nickname: memberName, action: "request" });
  await post(member, "friends", { nickname: "check_admin", action: "accept" });
  await expect(admin.getByLabel("Join call")).toBeVisible();
  expect(await post<number>(admin, "private", { account: memberName })).toBe(dm);
  await post(admin, `channels/${dm}/messages`, { body: "friends again" });
  expect((await snapshot(member, dm)).messages.at(-1)?.body).toBe("friends again");
  const group = { name: "Private group", members: [memberName, otherName] };
  expect((await admin.request.post("/api/groups", { data: group })).ok()).toBeFalsy();
  await apply({ friends: false });
  expect((await admin.request.post("/api/private", { data: { account: memberName } })).ok()).toBeFalsy();
  expect((await snapshot(member, dm)).channels.find(c => c.id === dm)?.can_send).toBe(false);
  expect((await member.request.post(`/api/channels/${dm}/messages`, { data: { body: "denied" } })).ok()).toBeFalsy();
  expect((await member.request.post(`/api/channels/${dm}/call`, { data: {} })).ok()).toBeFalsy();
  expect((await member.request.get(file)).ok()).toBeTruthy();
  await apply({ groupFriends: false, dmFriends: false });
  const id = await post<number>(admin, "groups", group);
  await post(member, `channels/${id}/messages`, { body: "group history" });
  await apply({ groups: false, direct: false, standalone: true, communities: false });
  expect((await member.request.get(file)).status()).toBe(404);
  expect((await member.request.post(`/api/channels/${room}/call`, { data: {} })).ok()).toBeFalsy();
  const publicID = await post<number>(member, "join", { name: "general" });
  expect((await snapshot(member, publicID)).messages).toHaveLength(0);
  await apply("Mixed");
  expect((await snapshot(member, id)).messages[0].body).toBe("group history");
  expect(await (await member.request.get(file)).body()).toEqual(Buffer.from([1, 0, 255]));
  expect((await snapshot(member, room)).messages[0].body).toBe("restored");
  expect((await snapshot(member)).friends.some(f => f.accepted)).toBe(true);
});

test("Mixed updates open controls, call permissions and guests immediately", async ({ browser }) => {
  await apply("Mixed");
  const guest = await browser.newPage({ baseURL, viewport: { width: 390, height: 844 } });
  try {
    await post(guest, "guest", { nickname: `guest_${suffix}` });
    const room = await post<number>(guest, "join", { name: `mixed_${suffix}` });
    await guest.goto("/");
    const signals: string[] = [];
    guest.on("websocket", socket => signals.push(new URL(socket.url()).port));
    await guest.getByLabel("Join call").click();
    await expect(guest.getByLabel("Microphone", { exact: true })).toHaveAttribute("aria-pressed", "false", { timeout: 15000 });
    await expect(guest.getByLabel("Camera", { exact: true })).toHaveAttribute("aria-pressed", "false");
    expect(signals).toContain("37880");
    expect(signals).not.toContain("17880");
    await guest.getByLabel("Camera", { exact: true }).click();
    await expect(guest.getByLabel("Camera", { exact: true })).toHaveAttribute("aria-pressed", "true");
    await guest.getByLabel("Find messages").click();
    await apply({ camera: false, screen: false, gifs: false, reactions: false, search: false, commands: false });
    await expect(guest.getByRole("dialog")).toHaveCount(0);
    await expect(guest.getByLabel("Camera", { exact: true })).toHaveCount(0);
    await expect(guest.getByLabel("Share screen")).toHaveCount(0);
    await expect(guest.getByLabel("Microphone", { exact: true })).toBeVisible();
    const call = await post<{ token: string }>(guest, `channels/${room}/call`, {});
    expect(JSON.parse(Buffer.from(call.token.split(".")[1], "base64url").toString()).video.canPublishSources).toEqual(["microphone"]);
    const gif = await guest.request.post(`/api/channels/${room}/messages`, { multipart: {
      file: { name: "ordinary.bin", mimeType: "application/octet-stream", buffer: Buffer.from("GIF89a12345678") },
    } });
    expect(gif.status()).toBe(400);
    const text = guest.getByLabel("Message", { exact: true });
    await text.fill("/identify never-post-this");
    await text.press("Enter");
    await expect(guest.getByRole("alert").filter({ hasText: "disabled" })).toBeVisible();
    expect((await snapshot(guest)).messages).toHaveLength(0);
    expect((await guest.request.post("/api/msg", { data: { nickname: "check_admin", body: "denied" } })).status()).toBe(403);
    await apply({ uploads: false, gifs: true });
    await storage("export", { target: "" });
    expect((await settings()).storage.exportStatus).toBe("Paused");
    await expect(guest.getByLabel("Attach file")).toHaveCount(0);
    expect((await guest.request.post(`/api/channels/${room}/messages`, { multipart: {
      file: { name: "fake.gif", mimeType: "image/gif", buffer: Buffer.from("ordinary file") },
    } })).status()).toBe(400);
    await text.fill("");
    const chooser = guest.waitForEvent("filechooser");
    await guest.getByLabel("Upload GIF").click();
    await (await chooser).setFiles({ name: "local.gif", mimeType: "image/gif",
      buffer: Buffer.from("R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==", "base64") });
    await guest.getByLabel("Send message").click();
    await expect(guest.getByRole("log")).toContainText("local.gif");
    const gifID = (await snapshot(guest, room)).messages.at(-1)!.id;
    const exported = () => isolated("exec", "-T", "database", "psql", "-U", "chaim_app", "-d", "chaim", "-Atc",
      `SELECT EXISTS(SELECT 1 FROM attachments WHERE message_id=${gifID} AND mime='image/gif') AND NOT changed FROM chaim_sync`);
    expect(exported()).toBe("f");
    await storage("export", { target: "Supabase export" });
    await expect.poll(exported, { timeout: 15000 }).toBe("t");
    await text.fill("private unsent draft");
    await post(admin, "join", { name: `mixed_${suffix}` });
    await apply({ guests: false });
    await expect(guest.getByRole("heading", { name: "Sign in" })).toBeVisible();
    expect((await guest.request.get("/api/state")).status()).toBe(401);
    await apply({ guests: true });
    await post(guest, "guest", { nickname: `guest_${suffix}` });
    expect(await post<number>(guest, "join", { name: `mixed_${suffix}` })).toBe(room);
    await guest.reload();
    await expect(text).toHaveValue("");
    await apply({ calls: false });
    await expect(admin.getByLabel("Join call")).toHaveCount(0);
    expect((await admin.request.post(`/api/channels/${(await snapshot(admin)).active}/call`, { data: {} })).status()).toBe(403);
  } finally { await guest.close(); }
});

test("Admin storage controls, PostgreSQL outage, draft recovery and verified restore", async () => {
  await apply("Mixed");
  const room = await post<number>(admin, "join", { name: `move_${suffix}` });
  await post(admin, `channels/${room}/messages`, { body: "before move" });
  await admin.getByRole("button", { name: "Global Settings" }).click();
  await admin.getByRole("button", { name: "Storage", exact: true }).click();
  const dialog = admin.getByRole("dialog");
  await dialog.getByRole("button", { name: "Create backup now" }).click();
  await expect(dialog).toContainText("backup: Completed", { timeout: 15000 });
  const backup = (await settings()).storage.job.backup;
  await dialog.getByRole("button", { name: "Restore backup" }).click();
  await dialog.getByLabel("Separate destination").selectOption("SQLite");
  await expect(dialog.getByLabel("Type RESTORE")).toBeVisible();
  await dialog.getByRole("button", { name: "Switch database" }).click();
  await dialog.getByLabel("Separate destination").selectOption("Local PostgreSQL");
  await dialog.getByLabel("ChaiM Admin password").fill(password!);
  await dialog.getByLabel("Type SWITCH").fill("SWITCH");
  await dialog.getByRole("button", { name: "Move and switch" }).click();
  await expect(dialog).toContainText("switch: Completed", { timeout: 20000 });
  await expect(dialog).toContainText("Main database: Local PostgreSQL");
  await dialog.getByLabel("Close", { exact: true }).click();
  await storage("cache", { directory: true, messages: true });
  const cannotDisable = await admin.request.post("/api/storage", { data: {
    version: (await settings()).version, action: "sqlite", confirm: "APPLY", sqlite: false,
  } });
  expect(cannotDisable.status()).toBe(400);
  expect((await snapshot(admin, room)).messages[0].body).toBe("before move");
  const message = await post<number>(admin, `channels/${room}/messages`, { body: "PostgreSQL message" });
  await post(member, "join", { name: `move_${suffix}` });
  await post(member, `messages/${message}/react`, { emoji: "like", add: true });
  expect((await snapshot(member, room)).messages.at(-1)?.reactions[0].mine).toBe(true);
  expect((await snapshot(admin, room)).messages.at(-1)?.reactions[0].mine).toBe(false);
  await storage("cache", { directory: false, messages: false });
  await storage("sqlite", { sqlite: false });
  await admin.getByRole("button", { name: `#move_${suffix}` }).click();
  const draft = admin.getByPlaceholder(`Message #move_${suffix}`, { exact: true });
  await draft.fill("unsent in the outage");
  await expect(admin.getByLabel("Send message")).toBeEnabled();
  isolated("pause", "primary");
  try {
    await admin.evaluate(() => window.dispatchEvent(new Event("focus")));
    await expect(admin.getByText(/Reconnecting to the main database/)).toBeVisible({ timeout: 18000 });
    await expect(admin.getByLabel("Send message")).toBeDisabled();
    await expect(draft).toHaveValue("unsent in the outage");
  } finally { isolated("unpause", "primary"); }
  await expect(admin.getByLabel("Send message")).toBeEnabled({ timeout: 20000 });
  await expect(draft).toHaveValue("unsent in the outage");
  expect((await snapshot(admin, room)).messages).toHaveLength(2);
  await storage("sqlite", { sqlite: true });
  await post(admin, "storage", { action: "restore", backup, target: "SQLite", password,
    confirm: "RESTORE", version: (await settings()).version });
  await expect(admin.getByRole("button", { name: "Start chatting" })).toBeVisible({ timeout: 20000 });
  await post(admin, "login", { nickname: "check_admin", password });
  expect((await settings()).storage.primary).toBe("SQLite");
  expect((await snapshot(admin, room)).messages.map(m => m.body)).toEqual(["before move"]);
});
