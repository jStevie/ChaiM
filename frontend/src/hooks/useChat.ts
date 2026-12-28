import { useCallback, useEffect, useRef, useState } from "react";
import { api, errorMessage, RequestError, type EntryOptions, type Snapshot } from "../lib/chat";

export function useChat() {
  const [state, setState] = useState<Snapshot | null>();
  const [entry, setEntry] = useState<EntryOptions>();
  const [paused, setPaused] = useState(false);
  const [error, setError] = useState("");
  const [live, setLive] = useState(false);
  const channel = useRef(0);
  const limit = useRef(60);
  const generation = useRef(0);
  const user = state?.identity;
  const userID = state?.me.id;
  const alerts = useRef(false);
  alerts.current = !!state?.flags.alerts;

  const loadEntry = useCallback(async () => {
    try {
      const options = await api<EntryOptions>("options");
      setEntry(options);
      setError("");
    } catch (cause) {
      setError(errorMessage(cause));
    }
  }, []);

  const refresh = useCallback(async (next?: number) => {
    if (next !== undefined) {
      channel.current = next;
      limit.current = 60;
    }
    const request = ++generation.current;
    try {
      const result = await api<Snapshot>(`state?channel=${channel.current}&limit=${limit.current}`);
      if (request !== generation.current) return;
      channel.current = result.active;
      sessionStorage.setItem("chaim:channel", String(result.active));
      setState(result);
      setEntry(undefined);
      setPaused(false);
      setError("");
    } catch (cause) {
      if (request !== generation.current) return;
      if (cause instanceof RequestError && cause.status === 401) {
        setState(null);
        setPaused(false);
        setError("");
        channel.current = 0;
        limit.current = 60;
        sessionStorage.removeItem("chaim:channel");
        await loadEntry();
      } else {
        if (cause instanceof TypeError || cause instanceof RequestError && cause.status === 503) setPaused(true);
        setError(errorMessage(cause));
      }
    }
  }, [loadEntry]);

  useEffect(() => { void refresh(Number(sessionStorage.getItem("chaim:channel"))); }, [refresh]);

  useEffect(() => {
    const pause = () => setPaused(true);
    window.addEventListener("chaim:reconnecting", pause);
    return () => window.removeEventListener("chaim:reconnecting", pause);
  }, []);

  const signedOut = state === null;
  useEffect(() => {
    if (!signedOut && !paused) return;
    const retry = () => { if (signedOut) void loadEntry(); else void refresh(); };
    const timer = setInterval(retry, 3500);
    window.addEventListener("focus", retry);
    return () => { clearInterval(timer); window.removeEventListener("focus", retry); };
  }, [signedOut, paused, loadEntry, refresh]);

  const themes = state?.flags.themes;
  useEffect(() => {
    if (!user) return;
    document.documentElement.dataset.theme = themes ? localStorage.getItem(`theme:${user}`) ?? "light" : "light";
    return () => { delete document.documentElement.dataset.theme; };
  }, [user, themes]);

  useEffect(() => {
    if (!user) return;
    let stopped = false;
    let retry: ReturnType<typeof setTimeout>;
    let socket: WebSocket;
    function connect() {
      const protocol = location.protocol === "https:" ? "wss" : "ws";
      socket = new WebSocket(`${protocol}://${location.host}/api/live`);
      socket.onopen = () => { setLive(true); void refresh(); };
      socket.onmessage = event => {
        const update: { channel?: number; sender?: number } = JSON.parse(event.data);
        void refresh();
        if (alerts.current && update.sender && update.sender !== userID && !document.hasFocus() &&
            localStorage.getItem(`alerts:${user}`) === "yes" && "Notification" in window &&
            Notification.permission === "granted") {
          try {
            const note = new Notification("ChaiM", { body: "You have a new message.", tag: `chat-${update.channel}` });
            note.onclick = () => { window.focus(); void refresh(update.channel); note.close(); };
          } catch (cause) {
            setError(`Notification failed: ${errorMessage(cause)}`);
          }
        }
      };
      socket.onclose = () => {
        if (stopped) return;
        setLive(false);
        void refresh();
        retry = setTimeout(connect, 2500);
      };
    }
    connect();
    const focus = () => { void refresh(); };
    window.addEventListener("focus", focus);
    return () => {
      stopped = true;
      clearTimeout(retry);
      socket.close();
      setLive(false);
      window.removeEventListener("focus", focus);
    };
  }, [user, userID, refresh]);

  const active = state?.active;
  const unread = state?.channels.find(c => c.id === active)?.unread;
  const last = state?.messages.at(-1)?.id;
  useEffect(() => {
    if (paused || !unread || !last || !document.hasFocus()) return;
    void api(`channels/${active}/read`, { last })
      .then(() => refresh()).catch(cause => setError(errorMessage(cause)));
  }, [active, unread, last, refresh, state, paused]);

  function older() {
    limit.current = Math.min(500, limit.current + 60);
    void refresh();
  }
  return { state, entry, refresh, error, paused, live: live && !paused, older, limit: limit.current };
}
