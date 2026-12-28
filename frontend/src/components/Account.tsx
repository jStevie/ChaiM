import { useState } from "react";
import { api, type EntryOptions } from "../lib/chat";
import { ActionForm, Mark } from "./Common";

type Mode = "guest" | "login" | "register" | "recover";

export function Account({ options, ready }: { options: EntryOptions; ready: () => Promise<void> }) {
  const [selected, setMode] = useState<Mode>(options.guests ? "guest" : "login");
  const mode = (selected === "guest" && !options.guests) || (selected === "register" && !options.registration)
    || (selected === "recover" && !options.recovery) ? "login" : selected;
  const titles: Record<Mode, string> = {
    guest: "Choose a nickname",
    login: options.guests ? "Identify your nickname" : "Sign in",
    register: options.guests ? "Register a nickname" : "Create an account",
    recover: "Recover your nickname",
  };
  const descriptions: Record<Mode, string> = {
    guest: "Join the conversation without creating an account.",
    login: "Identify with the password for your registered nickname.",
    register: "Choose a registered nickname and password.",
    recover: "Take back a nickname registered to you.",
  };
  const action: Record<Mode, string> = {
    guest: "Start chatting",
    login: options.guests ? "Identify" : "Sign in",
    register: options.guests ? "Register nickname" : "Create account",
    recover: "Recover nickname",
  };
  const path: Record<Mode, string> = {
    guest: "guest",
    login: "login",
    register: "register",
    recover: "recover",
  };
  return <main className="entry">
    <section className="welcome">
      <div className="brand"><Mark /> ChaiM</div>
      <div><span className="eyebrow">ChaiM / Chat</span>
        <h1>Come on in<span>.</span></h1>
        <p>{options.guests ? "Pick a nickname, join a channel, and start chatting." : "Sign in with your account to start chatting."}</p>
      </div>
      <svg aria-hidden="true" className="hills" viewBox="0 0 600 300" preserveAspectRatio="none">
        <circle cx="420" cy="145" r="80" fill="#ffc674" />
        <path d="M0 200Q90 70 250 170T600 105V300H0" fill="#338078" />
        <path d="M0 125Q130 275 335 194T600 195V300H0" fill="#69b998" />
        <path d="M0 255Q140 148 320 234T600 210V300H0" fill="#123f40" />
      </svg>
    </section>
    <section className="account">
      <div>
        <p className="eyebrow">ChaiM / Chat instance</p>
        <h2>{titles[mode]}</h2>
        <p>{descriptions[mode]}</p>
        <ActionForm key={mode} label={action[mode]} submit={async fields => {
          const values = Object.fromEntries(fields);
          await api(path[mode], values);
          await ready();
        }}>
          <label>Nickname<input name="nickname" autoComplete="username" placeholder="your_nick"
            required minLength={1} maxLength={24} pattern="[a-zA-Z0-9_]+" /></label>
          {mode !== "guest" && <label>Password<input name="password" type="password"
            minLength={10} maxLength={72} placeholder="At least 10 characters"
            autoComplete={mode === "register" ? "new-password" : "current-password"} required /></label>}
          {mode === "register" && options.inviteRegistration &&
            <label>Account invitation<input name="invite" required placeholder="Invitation code" /></label>}
        </ActionForm>
        <div className="entry-options">
          {options.guests && mode !== "guest" && <button className="link" onClick={() => setMode("guest")}>Continue as a guest</button>}
          {mode !== "login" && <button className="link" onClick={() => setMode("login")}>{options.guests ? "Identify a registered nickname" : "Sign in"}</button>}
          {options.registration && mode !== "register" && <button className="link" onClick={() => setMode("register")}>{titles.register}</button>}
          {options.recovery && mode !== "recover" && <button className="link" onClick={() => setMode("recover")}>Recover a nickname</button>}
        </div>
      </div>
    </section>
  </main>;
}
