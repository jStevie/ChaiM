import { randomBytes } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import type { Snapshot } from "../src/lib/chat";

async function register(page: Page) {
  const username = `tester_${randomBytes(5).toString("hex")}`;
  const password = randomBytes(16).toString("hex");
  await page.goto("/");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByText("Connected", { exact: true })).toBeVisible();
  return { username, password };
}

async function snapshot(page: Page, channel = 0): Promise<Snapshot> {
  const response = await page.request.get(`/api/state?channel=${channel}`);
  expect(response.ok()).toBeTruthy();
  return response.json();
}

test("two signed-in browsers receive messages live and keep them across refresh and login", async ({ page, browser }) => {
  const other = await browser.newPage({ baseURL: "http://127.0.0.1:3210" });
  try {
    const account = await register(page);
    await register(other);
    const body = `Hello from ${account.username}`;
    await page.getByLabel("Message", { exact: true }).fill(body);
    await page.getByLabel("Send message").click();
    await expect(other.getByText(body, { exact: true })).toBeVisible();
    await other.reload();
    await expect(other.getByText(body, { exact: true })).toBeVisible();
    await other.getByLabel("Message", { exact: true }).fill(`Reply to ${account.username}`);
    await other.getByLabel("Message", { exact: true }).press("Enter");
    await expect(page.getByText(`Reply to ${account.username}`)).toBeVisible();
    await page.getByLabel("My settings").click();
    await page.getByText("Sign out").click();
    await expect(page.getByText("Create your account")).toBeVisible();
    expect((await page.request.get("/api/state")).status()).toBe(401);
    await page.getByText("Sign in", { exact: true }).click();
    await page.getByLabel("Username").fill(account.username);
    await page.getByLabel("Password").fill(account.password);
    await page.getByRole("button", { name: "Sign in" }).click();
    await expect(page.getByText(body, { exact: true })).toBeVisible();
  } finally {
    await other.close();
  }
});

test("private server membership and roles govern access to channels", async ({ page, browser }) => {
  const other = await browser.newPage({ baseURL: "http://127.0.0.1:3210" });
  try {
    await register(page);
    await register(other);
    await page.getByLabel("Create or join a server").click();
    await page.getByLabel("Server name").fill("Private club");
    await page.getByRole("button", { name: "Create server", exact: true }).click();
    await expect(page.getByText("Copy invite code")).toBeVisible();
    const owner = await snapshot(page);
    const space = owner.spaces.find(s => s.name === "Private club")!;
    const channel = owner.channels.find(c => c.space === space.id)!;
    const outsider = await snapshot(other, channel.id);
    expect(outsider.channels.some(c => c.id === channel.id)).toBe(false);
    const post = () => other.request.post(`/api/channels/${channel.id}/messages`, { data: { body: "Hi" } });
    expect((await post()).status()).toBe(404);
    expect((await other.request.post("/api/join", { data: { invite: space.invite } })).ok()).toBeTruthy();
    expect((await post()).ok()).toBeTruthy();
    const create = () => other.request.post(`/api/spaces/${space.id}/channels`, { data: { name: "plans" } });
    expect((await create()).status()).toBe(404);
    const role = (role: string) => page.request.post(`/api/spaces/${space.id}/role`, {
      data: { role, user: outsider.me.id },
    });
    expect((await role("moderator")).ok()).toBeTruthy();
    expect((await create()).ok()).toBeTruthy();
    expect((await role("banned")).ok()).toBeTruthy();
    expect((await post()).status()).toBe(404);
    expect((await other.request.post("/api/join", { data: { invite: space.invite } })).status()).toBe(404);
  } finally {
    await other.close();
  }
});

test("friends can share files, reactions and a group without exposing their direct messages", async ({ page, browser }) => {
  const friend = await browser.newPage({ baseURL: "http://127.0.0.1:3210" });
  const third = await browser.newPage({ baseURL: "http://127.0.0.1:3210" });
  try {
    const owner = await register(page);
    const contact = await register(friend);
    const guest = await register(third);
    const second = (await snapshot(friend)).me.id;
    const thirdId = (await snapshot(third)).me.id;
    const start = (users: number[]) => page.request.post("/api/conversations", { data: { users, name: "Trip" } });
    expect((await start([second])).status()).toBe(400);
    await page.getByRole("button", { name: "Friends" }).click();
    await page.getByLabel("Friend's username").fill(contact.username);
    await page.getByText("Send friend request").click();
    await friend.getByRole("button", { name: /Friends/ }).click();
    await friend.getByLabel(`Accept ${owner.username}`).click();
    await page.getByRole("checkbox", { name: `@${contact.username}` }).check();
    await page.getByText("Open private chat").click();
    await expect(page.getByRole("heading", { name: contact.username, exact: true })).toBeVisible();
    const dm: number = await (await start([second])).json();
    const data = Buffer.from("R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==", "base64");
    await page.locator('input[type="file"]').setInputFiles({ name: "wave.gif", mimeType: "image/gif", buffer: data });
    await page.getByLabel("Send message").click();
    await expect(page.getByRole("img", { name: "wave.gif" })).toBeVisible();
    const message = (await snapshot(friend, dm)).messages[0];
    const path = `/api/files/${message.id}`;
    expect(await (await friend.request.get(path)).body()).toEqual(data);
    expect((await third.request.get(path)).status()).toBe(404);
    await page.getByLabel("React", { exact: true }).click();
    await page.getByLabel("React like").click();
    await expect.poll(async () => (await snapshot(friend, dm)).messages[0].reactions)
      .toEqual([{ emoji: "like", mine: false, count: 1 }]);
    await page.request.post("/api/friends", { data: { username: guest.username, action: "request" } });
    await third.request.post("/api/friends", { data: { username: owner.username, action: "accept" } });
    const group: number = await (await start([second, thirdId])).json();
    expect((await snapshot(third, group)).members).toHaveLength(3);
    expect((await snapshot(third, dm)).active).not.toBe(dm);
  } finally {
    await Promise.all([friend.close(), third.close()]);
  }
});
