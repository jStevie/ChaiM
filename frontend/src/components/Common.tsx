import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { X } from "lucide-react";
import { errorMessage } from "../lib/chat";

export interface ContextAction {
  label: string;
  run: () => void;
  disabled?: boolean;
}

export function ContextMenu({ x, y, actions, close }: {
  x: number; y: number; actions: ContextAction[]; close: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const outside = (event: PointerEvent) => {
      if (!ref.current?.contains(event.target as Node)) close();
    };
    const keyboard = (event: KeyboardEvent) => {
      if (event.key === "Escape") close();
    };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("keydown", keyboard);
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("keydown", keyboard);
    };
  }, [close]);
  return <div ref={ref} className="context-menu" role="menu" style={{
    left: Math.min(x, window.innerWidth - 240), top: Math.min(y, window.innerHeight - actions.length * 38 - 16),
  }}>
    {actions.map(action => <button key={action.label} role="menuitem" disabled={action.disabled} onClick={() => {
      close();
      action.run();
    }}>{action.label}</button>)}
  </div>;
}

export function Mark() {
  return <svg aria-hidden="true" width="38" height="38" viewBox="0 0 40 40" fill="none">
    <path fill="currentColor" d="M20 3C9 3 2 10 2 19c0 5 2 8 5 11l-2 8 10-4c2 1 4 1 6 1 10 0 17-7 17-16S31 3 20 3Z" />
    <path d="M12 21v-5m5 9V12m6 15V15m5 6v-4" stroke="var(--rail)" strokeWidth="3" strokeLinecap="round" />
  </svg>;
}

export function Avatar({ name, id }: { name: string; id: number | null }) {
  return <span className={`avatar hue${Math.abs(id ?? 0) % 5}`} aria-hidden="true">{Array.from(name)[0]?.toUpperCase()}</span>;
}

export function Modal({ title, close, children }: { title: string; close: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return <dialog ref={ref} aria-labelledby="dialog-title" onCancel={close}>
    <div className="row"><h2 id="dialog-title">{title}</h2>
      <button aria-label="Close" className="icon" onClick={close}><X /></button></div>
    {children}
  </dialog>;
}

export function ActionForm({ submit, label, children }: {
  submit: (fields: FormData) => Promise<void>; label: string; children?: ReactNode;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function run(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await submit(new FormData(event.currentTarget));
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setBusy(false);
    }
  }
  return <form className="stack" onSubmit={run}>
    {children}
    {error && <p className="error" role="alert">{error}</p>}
    <button className="primary" disabled={busy}>{busy ? "Working..." : label}</button>
  </form>;
}
