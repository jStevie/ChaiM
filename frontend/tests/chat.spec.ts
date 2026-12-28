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
  await expect(page.getByText("Connected", { exact: true })).toBeAttached();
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
    expect((await other.request.post(`/api/channels/${channel.id}/call`, { data: {} })).status()).toBe(404);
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
    await page.getByText("Server settings").click();
    await page.getByRole("button", { name: `Restore @${outsider.me.username}` }).click();
    await expect(page.getByText("Nobody is banned.")).toBeVisible();
    expect((await post()).ok()).toBeTruthy();
    await page.getByText("Replace invite code").click();
    await expect(page.getByRole("dialog")).not.toBeVisible();
    expect((await snapshot(page)).spaces.find(s => s.id === space.id)?.invite).not.toBe(space.invite);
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
    await page.reload();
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

test("profile and appearance persist on a narrow screen with keyboard messaging", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 740 });
  await register(page);
  await page.getByLabel("Open navigation").click();
  await page.getByLabel("My settings").click();
  await page.getByLabel("Display name").fill("Morning Star");
  await page.getByLabel("Theme on this device").selectOption("dark");
  await page.getByText("Save profile").click();
  await expect(page.locator("footer")).toContainText("Morning Star");
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  const text = page.getByLabel("Message", { exact: true });
  await text.fill("First line");
  await text.press("Shift+Enter");
  await text.pressSequentially("Second line");
  await text.press("Enter");
  await expect(page.getByRole("article").last()).toContainText("First line Second line");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
});

test("unread messages trigger opt-in alerts without leaking text and can be found and edited", async ({ page, browser }) => {
  const other = await browser.newPage({ baseURL: "http://127.0.0.1:3210" });
  try {
    await other.addInitScript(() => {
      document.hasFocus = () => false;
      Object.defineProperty(window, "Notification", { value: class {
        static permission = "granted";
        static async requestPermission() { return "granted"; }
        constructor(title: string, options: NotificationOptions) {
          document.documentElement.dataset.alert = `${title}: ${options.body}`;
        }
      } });
    });
    const sender = await register(page);
    await register(other);
    await other.getByLabel("My settings").click();
    await other.getByText("Desktop alerts", { exact: false }).click();
    await other.getByLabel("Close", { exact: true }).click();
    const message = `Test ${sender.username}`;
    await page.getByLabel("Message", { exact: true }).fill(message);
    await page.getByLabel("Send message").click();
    await expect(other.locator("html")).toHaveAttribute("data-alert", "ChaiM: You have a new message.");
    const article = page.getByRole("article").filter({ hasText: message });
    await article.hover();
    await article.getByLabel("Edit message").click();
    await page.getByLabel("Edit text").fill(`${message} revised`);
    await page.getByText("Save message").click();
    await expect(other.getByText(`${message} revised`)).toBeVisible();
    await other.getByLabel("Find messages").click();
    await other.getByLabel("Search loaded messages").fill(sender.username);
    await expect(other.getByRole("dialog")).toContainText(`${message} revised`);
    await article.hover();
    await article.getByLabel("Delete message").click();
    await page.getByText("Confirm deletion").click();
    await expect(other.getByRole("dialog")).toContainText("No matches");
  } finally {
    await other.close();
  }
});

test.describe("local media", () => {
  test("two callers receive synthetic microphone, camera and screen tracks", async ({ page, browser }) => {
    test.setTimeout(60000);
    const other = await browser.newPage({ baseURL: "http://127.0.0.1:3210" });
    try {
      await page.addInitScript(() => {
        navigator.mediaDevices.getDisplayMedia = async () => {
          const canvas = document.createElement("canvas");
          const ctx = canvas.getContext("2d")!;
          setInterval(() => ctx.fillRect(0, 0, 100, 100), 100);
          return canvas.captureStream(10);
        };
      });
      await register(page);
      await register(other);
      await page.getByLabel("Join call").click();
      await other.getByLabel("Join call").click();
      await expect(page.getByText("2 in call")).toBeVisible({ timeout: 15000 });
      await expect(page.getByLabel("Microphone")).toHaveAttribute("aria-pressed", "false");
      await page.getByLabel("Microphone").click();
      await expect.poll(() => other.locator("audio").evaluateAll(elements =>
        elements.some(el => el instanceof HTMLAudioElement && el.currentTime > 0)), { timeout: 10000 }).toBeTruthy();
      await page.getByLabel("Camera", { exact: true }).click();
      await expect.poll(() => other.locator("video").evaluateAll(elements =>
        elements.filter(el => el instanceof HTMLVideoElement && el.videoWidth > 0).length), { timeout: 10000 }).toBe(1);
      await page.getByLabel("Share screen").click();
      await expect.poll(() => other.locator("video").evaluateAll(elements =>
        elements.filter(el => el instanceof HTMLVideoElement && el.videoWidth > 0).length), { timeout: 10000 }).toBe(2);
      await page.getByLabel("Leave call").click();
      await expect(other.getByText("1 in call")).toBeVisible();
    } finally {
      await other.close();
    }
  });
});
