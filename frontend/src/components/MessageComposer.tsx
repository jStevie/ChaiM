import { useEffect, useRef, useState, type FormEvent } from "react";
import { Paperclip, Send, Smile, X } from "lucide-react";
import { api, channelTitle, errorMessage, reactions, type Channel, type Message, type Snapshot } from "../lib/chat";
import { ActionForm, Modal } from "./Common";
import type { Navigate } from "./Navigation";

type Dialog = "help" | "identify" | "recover" | "register" | "list";

export function MessageComposer({ channel, state, paused, refresh, select, reply, cancelReply }: {
  channel: Channel; state: Snapshot; paused: boolean; refresh: () => Promise<void>; select: Navigate;
  reply?: Message; cancelReply: () => void;
}) {
  const { flags, me } = state;
  const draft = `chaim:draft:${state.identity}:${channel.conversation_key}`;
  const [body, updateBody] = useState(() => sessionStorage.getItem(draft) ?? "");
  function setBody(text: string) {
    updateBody(text);
    if (!text || text.trimStart().startsWith("/")) sessionStorage.removeItem(draft);
    else sessionStorage.setItem(draft, text);
  }
  const allowed: Record<string, boolean> = {
    "/join": flags.standalone, "/part": flags.standalone, "/nick": flags.nickChanges,
    "/msg": flags.direct && flags.nicknameDMs && (me.identified || flags.guestDMs && !flags.dmFriends),
    "/identify": true, "/recover": flags.recovery, "/register": !!me.guest && flags.registration,
    "/register-channel": me.identified && flags.standalone && flags.registerChannels,
    "/history": flags.standalone && flags.history && me.identified,
    "/list": flags.standalone && flags.listings, "/help": true,
  };
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [dialog, setDialog] = useState<Dialog>();
  const [recoverNick, setRecoverNick] = useState("");
  const input = useRef<HTMLTextAreaElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File>();
  const [emoji, setEmoji] = useState(false);
  useEffect(() => {
    if (reply) input.current?.focus();
  }, [reply]);
  function pick(gif: boolean) {
    if (!picker.current) return;
    picker.current.accept = gif ? "image/gif" : "";
    picker.current.click();
  }
  async function command(text: string) {
    const [raw, ...rest] = text.trim().split(/\s+/);
    const cmd = raw.toLowerCase();
    const args = rest;
    if (!flags.commands || allowed[cmd] === false) throw new Error("That command is disabled. Nothing was sent.");
    if (cmd === "/help") { setDialog("help"); return; }
    if (cmd === "/identify") { setDialog("identify"); return; }
    if (cmd === "/recover") {
      setRecoverNick(args[0] ?? state.me.username);
      setDialog("recover");
      return;
    }
    if (cmd === "/register") { setDialog("register"); return; }
    if (cmd === "/list") { setDialog("list"); return; }
    if (cmd === "/join") {
      if (!args[0]) throw new Error("Usage: /join #channel");
      const id = await api<number>("join", { name: args[0] });
      select(id);
      return;
    }
    if (cmd === "/part") {
      const name = args[0]?.replace(/^#/, "");
      await api("part", name ? { name } : { channel: channel.id });
      await refresh();
      return;
    }
    if (cmd === "/nick") {
      if (!args[0]) throw new Error("Usage: /nick nickname");
      await api("nick", { nickname: args[0] });
      await refresh();
      return;
    }
    if (cmd === "/msg") {
      const [nickname, ...message] = args;
      if (!nickname || !message.length) throw new Error("Usage: /msg nickname message");
      const result = await api<{ channel: number }>("msg", { nickname, body: message.join(" ") });
      select(result.channel);
      return;
    }
    if (cmd === "/register-channel") {
      const name = args[0]?.replace(/^#/, "");
      const target = state.channels.find(c => !c.direct && !c.private_group && !c.community_id && c.name.toLowerCase() === name?.toLowerCase());
      if (!target) throw new Error("Join that channel first. Usage: /register-channel #channel");
      await api(`channels/${target.id}/register`, {});
      await refresh();
      return;
    }
    if (cmd === "/history") {
      const enabled = args[0]?.toLowerCase();
      if (!["on", "off"].includes(enabled ?? "")) throw new Error("Usage: /history on|off");
      await api(`channels/${channel.id}/settings`, { keepHistory: enabled === "on" });
      await refresh();
      return;
    }
    throw new Error(`Unknown command: ${cmd}. Type /help for available commands.`);
  }
  async function send(event: FormEvent) {
    event.preventDefault();
    if (paused || busy || (!file && !body.trim())) return;
    setError("");
    setBusy(true);
    try {
      if (body.trim().startsWith("/")) {
        if (file) throw new Error("Remove the attachment before using a command. Nothing was sent.");
        await command(body);
      } else {
        const form = new FormData();
        if (file) {
          form.append("file", file);
          form.append("body", body);
          if (reply) form.append("replyTo", String(reply.id));
        }
        await api(`channels/${channel.id}/messages`, file ? form : { body, replyTo: reply?.id });
        cancelReply();
        await refresh();
      }
      setFile(undefined);
      setEmoji(false);
      setBody("");
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setBusy(false);
      input.current?.focus();
    }
  }
  return <div className="compose">
    {error && <p role="alert" className="error">{error}</p>}
    {flags.emoji && emoji && <div className="emoji">{[...Object.values(reactions), "\u{1f604}", "\u{1f44b}", "\u{1f64c}", "\u{1f680}", "\u{1f525}", "\u{1f60e}"].map(symbol =>
      <button key={symbol} disabled={busy} onClick={() => {
        const text = input.current!;
        setBody(body.slice(0, text.selectionStart) + symbol + body.slice(text.selectionEnd));
        text.focus();
      }}>{symbol}</button>)}</div>}
    {file && <div className="row">{file.name}<button className="icon" disabled={busy}
      aria-label="Remove attachment" onClick={() => setFile(undefined)}><X /></button></div>}
    {reply && <div className="row replying"><span>Replying to <strong>{reply.display}</strong></span>
      <button className="icon" disabled={busy} aria-label="Cancel reply" onClick={cancelReply}><X /></button></div>}
    <input hidden ref={picker} type="file" onChange={event => {
      const chosen = event.target.files?.[0];
      if (chosen && chosen.size <= 5 * 1024 * 1024 && chosen.size > 0) {
        setFile(chosen);
        setError("");
      } else {
        setError("Choose a non-empty file up to 5 MB.");
      }
      event.target.value = "";
    }} />
    <form onSubmit={send}>
      {flags.uploads && <button disabled={busy} type="button" className="icon" aria-label="Attach file" title="Attach file (5 MB)" onClick={() => pick(false)}><Paperclip /></button>}
      <textarea ref={input} aria-label="Message" placeholder={`Message ${channelTitle(channel)}`}
        rows={1} value={body} readOnly={busy} maxLength={4000} onChange={e => setBody(e.target.value)}
        onKeyDown={e => {
          if (e.key === "Escape" && reply) {
            e.preventDefault();
            cancelReply();
          }
          if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault();
            e.currentTarget.form?.requestSubmit();
          }
        }} />
      {flags.gifs && <button disabled={busy} type="button" className="icon gif" aria-label="Upload GIF" title="Upload a GIF" onClick={() => pick(true)}>GIF</button>}
      {flags.emoji && <button type="button" className="icon" aria-label="Emoji" aria-expanded={emoji} onClick={() => setEmoji(!emoji)}><Smile /></button>}
      <button className="primary" aria-label="Send message" disabled={paused || (!file && !body.trim()) || busy}><Send /></button>
    </form>
    <small>Enter to send &middot; Shift + Enter for a new line{flags.commands && " · /help for IRC commands"}</small>
    {flags.commands && dialog === "help" && <Modal title="IRC-style commands" close={() => setDialog(undefined)}>
      <ul className="command-list">
        {allowed["/join"] && <li><code>/join #channel</code> Join a top-level channel</li>}
        {allowed["/part"] && <li><code>/part [#channel]</code> Leave a top-level channel</li>}
        {allowed["/nick"] && <li><code>/nick nickname</code> Change your current nickname</li>}
        {allowed["/msg"] && <li><code>/msg nickname message</code> Send a private message</li>}
        <li><code>/identify</code> Enter your registered nickname and password securely</li>
        {allowed["/recover"] && <li><code>/recover nickname</code> Recover a registered nickname securely</li>}
        {allowed["/register"] && <li><code>/register</code> Register your current nickname securely</li>}
        {allowed["/register-channel"] && <li><code>/register-channel #channel</code> Keep a channel when empty</li>}
        {allowed["/history"] && <li><code>/history on|off</code> Choose history retention for your registered channel</li>}
        {allowed["/list"] && <li><code>/list</code> Browse channels listed by staff</li>}
        <li><code>/help</code> Show this list</li>
      </ul>
    </Modal>}
    {flags.commands && allowed["/list"] && dialog === "list" && <Modal title="Listed channels" close={() => setDialog(undefined)}>
      {!state.directory.length && <p>No channels are listed right now.</p>}
      {state.directory.map(item => <div className="row" key={item.id}>
        <span>#{item.name}</span><button className="primary" onClick={async () => {
          const id = await api<number>("join", { name: item.name });
          setDialog(undefined);
          select(id);
        }}>Join</button>
      </div>)}
    </Modal>}
    {flags.commands && dialog === "identify" && <Modal title="Identify your nickname" close={() => setDialog(undefined)}>
      <ActionForm label="Identify" submit={async fields => {
        await api("identify", Object.fromEntries(fields));
        setDialog(undefined);
        await refresh();
      }}>
        <label>Registered nickname<input name="nickname" defaultValue={state.me.username} required /></label>
        <label>Password<input name="password" type="password" autoComplete="current-password" required /></label>
      </ActionForm>
    </Modal>}
    {flags.commands && allowed["/recover"] && dialog === "recover" && <Modal title="Recover nickname" close={() => setDialog(undefined)}>
      <ActionForm label="Recover nickname" submit={async fields => {
        await api("recover", Object.fromEntries(fields));
        setDialog(undefined);
        await refresh();
      }}>
        <label>Registered nickname<input name="nickname" defaultValue={recoverNick} required /></label>
        <label>Password<input name="password" type="password" autoComplete="current-password" required /></label>
      </ActionForm>
    </Modal>}
    {flags.commands && allowed["/register"] && dialog === "register" && <Modal title="Register nickname" close={() => setDialog(undefined)}>
      <ActionForm label="Register nickname" submit={async fields => {
        await api("register-nick", { nickname: state.me.username, password: fields.get("password") });
        setDialog(undefined);
        await refresh();
      }}>
        <p>Register the nickname you are currently using so you can identify and recover it later.</p>
        <label>Password<input name="password" type="password" autoComplete="new-password" minLength={10} maxLength={72} required /></label>
      </ActionForm>
    </Modal>}
  </div>;
}
