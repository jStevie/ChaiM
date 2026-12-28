import { randomBytes } from "node:crypto";
import { execFileSync } from "node:child_process";
import { join, resolve } from "node:path";
import { expect, test, type Page } from "@playwright/test";
import type { Snapshot } from "../src/lib/chat";

const baseURL = process.env.CHAIM_TEST_URL;

test.beforeAll(async ({ browser }) => {
  const password = process.env.CHAIM_TEST_PASSWORD;
  if (baseURL !== "http://127.0.0.1:33210" || !password) throw new Error("Use the disposable chaim-check project and a test-only password.");
  const page = await browser.newPage({ baseURL });
  try {
    const options = await (await page.request.get("/api/options")).json();
    if (options.setup) {
      const code = execFileSync("docker", ["compose", "--env-file", ".env.example", "-p", "chaim-check",
        "-f", join("infrastructure", "compose.yml"), "-f", join("infrastructure", "compose.test.yml"),
        "exec", "-T", "app", "/chaim", "authorize"], { cwd: resolve(".."), encoding: "utf8" }).trim();
      await page.goto("/");
      await page.getByLabel("Operator setup code").fill(code);
      await page.getByLabel("Admin nickname").fill("check_admin");
      await page.getByLabel("Admin password").fill(password);
      await page.getByLabel("Use Classic settings").check();
      await page.getByRole("button", { name: "Finish setup" }).click();
      await expect(page.getByRole("heading", { name: "#general", exact: true })).toBeVisible();
      const classic = await snapshot(page);
      expect(classic.channels.map(c => c.name)).toEqual(["general", "introductions", "ideas"]);
      expect(classic.communities[0].role).toBe("owner");
      expect(classic.flags.guests).toBe(false);
    } else {
      expect((await page.request.post("/api/login", { data: { nickname: "check_admin", password } })).ok()).toBeTruthy();
      await page.goto("/");
    }
    if (!(await snapshot(page)).flags.guests) {
      await page.getByRole("button", { name: "Global Settings" }).click();
      await page.getByRole("button", { name: "IRC", exact: true }).click();
      await page.getByRole("button", { name: /Review changes/ }).click();
      await page.getByRole("button", { name: "Apply changes" }).click();
      await expect(page.getByText("Changes applied.", { exact: true })).toBeVisible();
    }
  } finally {
    await page.close();
  }
});

function nickname() {
  return `guest_${randomBytes(4).toString("hex")}`;
}

async function enterAsGuest(page: Page, nick = nickname()) {
  await page.goto("/");
  await page.getByLabel("Nickname").fill(nick);
  await page.getByRole("button", { name: "Start chatting" }).click();
  await expect(page.getByText("Connected", { exact: true })).toBeAttached();
  return nick;
}

async function snapshot(page: Page, channel = 0): Promise<Snapshot> {
  const response = await page.request.get(`/api/state?channel=${channel}`);
  expect(response.ok()).toBeTruthy();
  return response.json();
}

test("guests join and chat in a top-level channel; transient channels disappear when empty", async ({ page, browser }) => {
  const other = await browser.newPage({ baseURL });
  const third = await browser.newPage({ baseURL, viewport: { width: 390, height: 844 } });
  try {
    await enterAsGuest(page);
    await enterAsGuest(other);
    const joined = await page.request.post("/api/join", { data: { name: "#temporary" } });
    expect(joined.ok()).toBeTruthy();
    const channel: number = await joined.json();
    expect((await other.request.post("/api/join", { data: { name: "temporary" } })).ok()).toBeTruthy();
    await page.reload();
    await other.reload();
    await page.getByLabel("Message", { exact: true }).fill("Hello, guest");
    await page.getByLabel("Send message").click();
    await expect(other.getByText("Hello, guest", { exact: true })).toBeVisible();
    await page.request.post("/api/part", { data: { channel } });
    expect((await snapshot(other, channel)).messages).toHaveLength(1);
    await other.request.post("/api/part", { data: { channel } });
    await enterAsGuest(third);
    await expect(third.getByLabel("Join or create channel")).toBeVisible();
    await expect(third.getByRole("navigation", { name: "Communities" })).toHaveCount(0);
    await third.request.post("/api/join", { data: { name: "temporary" } });
    expect((await snapshot(third)).messages).toHaveLength(0);
  } finally {
    await Promise.all([other.close(), third.close()]);
  }
});

test("registration protects a nickname on request and recovers a persistent channel with history", async ({ page, browser }) => {
  const other = await browser.newPage({ baseURL });
  try {
    const nick = await enterAsGuest(page);
    const password = randomBytes(12).toString("hex");
    const registered = await page.request.post("/api/register-nick", { data: { nickname: nick, password } });
    expect(registered.ok()).toBeTruthy();
    const joined = await page.request.post("/api/join", { data: { name: "persist" } });
    const channel: number = await joined.json();
    await page.request.post(`/api/channels/${channel}/register`, { data: {} });
    await page.request.post(`/api/channels/${channel}/settings`, { data: { keepHistory: true } });
    await page.reload();
    await page.getByLabel("Message", { exact: true }).fill("Saved channel history");
    await page.getByLabel("Send message").click();
    await expect(page.getByRole("log")).toContainText("Saved channel history");
    expect((await page.request.post("/api/part", { data: { channel } })).ok()).toBeTruthy();
    expect((await page.request.post("/api/join", { data: { name: "persist" } })).ok()).toBeTruthy();
    expect((await snapshot(page)).messages.map(message => message.body)).toContain("Saved channel history");

    await page.getByLabel("My settings").click();
    await page.getByLabel("Require identification to use my registered nicknames").check();
    await page.getByRole("button", { name: "Save profile" }).click();
    const blocked = await other.request.post("/api/guest", { data: { nickname: nick } });
    expect(blocked.status()).toBe(409);
  } finally {
    await other.close();
  }
});

test("IRC commands rename guests, create private messages, and keep credentials out of chat", async ({ page, browser }) => {
  const other = await browser.newPage({ baseURL });
  try {
    await enterAsGuest(page);
    const recipient = await enterAsGuest(other);
    await page.request.post("/api/join", { data: { name: "commands" } });
    await other.request.post("/api/join", { data: { name: "commands" } });
    await page.reload();
    await other.reload();
    const input = page.getByLabel("Message", { exact: true });
    await input.fill("/nick command_guest");
    await input.press("Enter");
    await expect(page.locator("footer")).toContainText("command_guest");
    await input.fill(`/msg ${recipient} private hello`);
    await input.press("Enter");
    await expect(page.getByText("private hello", { exact: true })).toBeVisible();
    await input.fill("/help");
    await input.press("Enter");
    await expect(page.getByRole("dialog")).toContainText("/recover nickname");
    await expect(page.getByRole("log")).not.toContainText("/help");
  } finally {
    await other.close();
  }
});

test("owner can grant and remove a temporary guest moderator", async ({ page, browser }) => {
  const other = await browser.newPage({ baseURL });
  try {
    await enterAsGuest(page);
    const guest = await enterAsGuest(other);
    const joined = await page.request.post("/api/join", { data: { name: "moderated" } });
    const channel: number = await joined.json();
    await other.request.post("/api/join", { data: { name: "moderated" } });
    const user = (await snapshot(other)).me.id;
    expect((await page.request.post(`/api/channels/${channel}/role`, {
      data: { user, role: "moderator" },
    })).ok()).toBeTruthy();
    expect((await snapshot(page, channel)).members.find(member => member.username === guest)?.role).toBe("moderator");
    expect((await page.request.post(`/api/channels/${channel}/role`, {
      data: { user, role: "member" },
    })).ok()).toBeTruthy();
    expect((await snapshot(page, channel)).members.find(member => member.username === guest)?.role).toBe("member");
  } finally {
    await other.close();
  }
});

test("offline private messages survive a guest reconnect only after identification", async ({ page, browser }) => {
  const sender = await browser.newPage({ baseURL });
  try {
    const nick = await enterAsGuest(page);
    const password = randomBytes(12).toString("hex");
    expect((await page.request.post("/api/register-nick", {
      data: { nickname: nick, password },
    })).ok()).toBeTruthy();
    await page.request.post("/api/logout", { data: {} });

    await enterAsGuest(sender);
    const sent = await sender.request.post("/api/msg", {
      data: { nickname: nick, body: "Offline message, delivered after identification" },
    });
    expect(sent.ok()).toBeTruthy();
    const direct = await sent.json() as { channel: number };

    await enterAsGuest(page);
    await page.request.post("/api/join", { data: { name: "identify-here" } });
    await page.reload();
    const input = page.getByLabel("Message", { exact: true });
    await input.fill("/identify");
    await input.press("Enter");
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Registered nickname").fill(nick);
    await dialog.getByLabel("Password").fill(password);
    await dialog.getByRole("button", { name: "Identify", exact: true }).click();
    await expect(page.locator("footer")).toContainText(nick);
    expect((await snapshot(page, direct.channel)).messages.map(message => message.body))
      .toContain("Offline message, delivered after identification");
    await expect(page.getByRole("log")).not.toContainText(password);
  } finally {
    await sender.close();
  }
});

test("a registered account recovers a nickname currently used by a guest", async ({ page, browser }) => {
  const guest = await browser.newPage({ baseURL });
  try {
    const claimed = await enterAsGuest(guest);
    const accountNick = await enterAsGuest(page);
    const password = randomBytes(12).toString("hex");
    expect((await page.request.post("/api/register-nick", {
      data: { nickname: accountNick, password },
    })).ok()).toBeTruthy();
    expect((await page.request.post("/api/register-nick", {
      data: { nickname: claimed, password },
    })).ok()).toBeTruthy();
    expect((await page.request.post("/api/recover", {
      data: { nickname: claimed, password },
    })).ok()).toBeTruthy();
    expect((await snapshot(page)).me.username).toBe(claimed);
    expect((await snapshot(guest)).me.username).not.toBe(claimed);
  } finally {
    await guest.close();
  }
});
