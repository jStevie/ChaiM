import { api } from "../lib/chat";
import { ActionForm, Mark } from "./Common";

export function Setup({ preset, ready }: { preset: string; ready: () => Promise<void> }) {
  return <main className="entry setup">
    <section className="welcome">
      <div className="brand"><Mark /> ChaiM</div>
      <div><span className="eyebrow">First run / {preset}</span>
        <h1>Make it yours<span>.</span></h1>
        <p>Public entry is closed. The ChaiM Operator can authorize this one-time setup from the host.</p>
      </div>
    </section>
    <section className="account"><div>
      <p className="eyebrow">One-time setup</p>
      <h2>Create the first ChaiM Admin</h2>
      <p>This account will manage Global Settings and own ChaiM Commons.</p>
      <ActionForm label="Finish setup" submit={async fields => {
        await api("setup", { ...Object.fromEntries(fields), reviewed: true });
        await ready();
      }}>
        <label>Operator setup code<input name="code" required type="password" autoComplete="off" />
          <small>Use the private code from the Operator. It expires in 10 minutes.</small></label>
        <label>Admin nickname<input name="nickname" autoComplete="username" required maxLength={24} pattern="[a-zA-Z0-9_]+" /></label>
        <label>Admin password<input name="password" autoComplete="new-password" required type="password"
          minLength={10} maxLength={72} placeholder="At least 10 characters" /></label>
        <p>{preset === "Classic"
          ? "Classic starts with accounts, Commons, #general, #introductions, #ideas, Friends and private groups. No guests or top-level channels."
          : "Keep the existing IRC setup: guest nicknames, top-level channels and commands. Communities stay hidden."}</p>
        <label className="choice"><input type="checkbox" required /> Use {preset} settings. I can change them later.</label>
      </ActionForm>
    </div></section>
  </main>;
}
