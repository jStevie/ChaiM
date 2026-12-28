import { useCallback, useEffect, useRef, useState } from "react";
import { api, errorMessage, RequestError, type Snapshot } from "../lib/chat";

export function useChat() {
  const [state, setState] = useState<Snapshot | null>();
  const [error, setError] = useState("");
  const [live, setLive] = useState(false);
  const channel = useRef(0);
  const limit = useRef(60);
  const generation = useRef(0);
  const user = state?.me.id;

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
      setError("");
    } catch (cause) {
      if (request !== generation.current) return;
      if (cause instanceof RequestError && cause.status === 401) {
        setState(null);
        setError("");
        channel.current = 0;
        sessionStorage.removeItem("chaim:channel");
      } else {
        setError(errorMessage(cause));
      }
    }
  }, []);

  useEffect(() => { void refresh(Number(sessionStorage.getItem("chaim:channel"))); }, [refresh]);

  useEffect(() => {
    if (!user) return;
    document.documentElement.dataset.theme = localStorage.getItem(`theme:${user}`) ?? "light";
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
        if (update.sender && update.sender !== user && !document.hasFocus() &&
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
      delete document.documentElement.dataset.theme;
      window.removeEventListener("focus", focus);
    };
  }, [user, refresh]);

  const active = state?.active;
  const unread = state?.channels.find(c => c.id === active)?.unread;
  const last = state?.messages.at(-1)?.id;
  useEffect(() => {
    if (!unread || !last || !document.hasFocus()) return;
    void api(`channels/${active}/read`, { last })
      .then(() => refresh()).catch(cause => setError(errorMessage(cause)));
  }, [active, unread, last, refresh, state]);

  function older() {
    limit.current = Math.min(500, limit.current + 60);
    void refresh();
  }
  return { state, refresh, error, live, older, limit: limit.current };
}
