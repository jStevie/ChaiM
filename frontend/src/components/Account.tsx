import { useState } from "react";
import { api } from "../lib/chat";
import { ActionForm, Mark } from "./Common";

export function Account({ ready }: { ready: () => Promise<void> }) {
  const [signup, setSignup] = useState(true);
  return <main className="entry">
    <section className="welcome">
      <div className="brand"><Mark /> ChaiM</div>
      <div><span className="eyebrow">Your space, your people</span>
        <h1>Come on in<span>.</span></h1>
        <p>Make a space for your group, share ideas and keep the conversation going.</p>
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
        <p className="eyebrow">ChaiM / Local workspace</p>
        <h2>{signup ? "Create your account" : "Welcome back"}</h2>
        <p>{signup ? "Join everyone in ChaiM Commons." : "Sign in to your conversations."}</p>
        <ActionForm key={String(signup)} label={signup ? "Create account" : "Sign in"} submit={async fields => {
          await api(signup ? "register" : "login", Object.fromEntries(fields));
          await ready();
        }}>
          <label>Username<input name="username" autoComplete="username" placeholder="your_name"
            required minLength={3} maxLength={24} pattern="[a-zA-Z0-9_]+" /></label>
          <label>Password<input name="password" type="password" minLength={10} maxLength={72}
            placeholder="At least 10 characters" autoComplete={signup ? "new-password" : "current-password"} required /></label>
        </ActionForm>
        <p>{signup ? "Already a member?" : "New here?"} <button className="link" onClick={() => setSignup(!signup)}>
          {signup ? "Sign in" : "Create account"}</button></p>
      </div>
    </section>
  </main>;
}
