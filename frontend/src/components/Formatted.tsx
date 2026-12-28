import { Fragment, useState, type ReactNode } from "react";

type Options = { formatting: boolean; mentions: boolean; people: Set<string>; me: string };

// Builds React elements only; message text is never inserted as HTML.
const fence = /```(?:[\w+-]*\n)?([\s\S]*?)```/g;
const rich = new RegExp([
  "`(?<code>[^`\\n]+)`",
  "\\|\\|(?<spoiler>[\\s\\S]+?)\\|\\|",
  "\\*\\*(?<bold>[\\s\\S]+?)\\*\\*",
  "~~(?<strike>[\\s\\S]+?)~~",
  "\\*(?<italic>[^*\\s](?:[^*\\n]*[^*\\s])?)\\*",
  "(?<link>https?://[^\\s<>\"]*[^\\s<>\".,:;'!?)\\]])",
  "(?<![\\w@])@(?<mention>[A-Za-z0-9_]{1,24})",
].join("|"), "g");
const mentionOnly = /(?<![\w@])@(?<mention>[A-Za-z0-9_]{1,24})/g;

export function Formatted({ text, ...options }: { text: string } & Options) {
  if (!options.formatting) return <>{inline(text, options)}</>;
  const out: ReactNode[] = [];
  let last = 0;
  const segment = (end?: number) => {
    let part = text.slice(last, end);
    if (last) part = part.replace(/^\n/, "");
    if (end !== undefined) part = part.replace(/\n$/, "");
    return lines(part, options, out.length);
  };
  for (const match of text.matchAll(fence)) {
    out.push(...segment(match.index));
    out.push(<pre key={out.length}><code>{match[1].replace(/\n$/, "")}</code></pre>);
    last = match.index + match[0].length;
  }
  out.push(...segment());
  return <>{out}</>;
}

function lines(text: string, options: Options, start: number) {
  const out: ReactNode[] = [];
  let run: string[] = [];
  let quote = false;
  const flush = () => {
    if (!run.length) return;
    const content = inline(run.join("\n"), options);
    const key = start + out.length;
    out.push(quote ? <blockquote key={key}>{content}</blockquote> : <Fragment key={key}>{content}</Fragment>);
    run = [];
  };
  if (!text) return out;
  for (const line of text.split("\n")) {
    const quoted = /^> ?/.test(line);
    if (quoted !== quote) {
      flush();
      quote = quoted;
    }
    run.push(quoted ? line.replace(/^> ?/, "") : line);
  }
  flush();
  return out;
}

function inline(text: string, options: Options): ReactNode[] {
  if (!options.formatting && !options.mentions) return [text];
  const out: ReactNode[] = [];
  let last = 0;
  for (const match of text.matchAll(options.formatting ? rich : mentionOnly)) {
    if (match.index > last) out.push(text.slice(last, match.index));
    out.push(token(match, options, out.length));
    last = match.index + match[0].length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

function token(match: RegExpExecArray | RegExpMatchArray, options: Options, key: number): ReactNode {
  const g = match.groups!;
  if (g.code !== undefined) return <code key={key}>{g.code}</code>;
  if (g.spoiler !== undefined) return <Spoiler key={key} text={g.spoiler} options={options} />;
  if (g.bold !== undefined) return <strong key={key}>{inline(g.bold, options)}</strong>;
  if (g.strike !== undefined) return <s key={key}>{inline(g.strike, options)}</s>;
  if (g.italic !== undefined) return <em key={key}>{inline(g.italic, options)}</em>;
  if (g.link !== undefined) return <a key={key} href={g.link} target="_blank" rel="noopener noreferrer nofollow">{g.link}</a>;
  const name = g.mention.toLowerCase();
  if (!options.mentions || !options.people.has(name)) return match[0];
  return <span key={key} className={name === options.me ? "mention me" : "mention"}>@{g.mention}</span>;
}

function Spoiler({ text, options }: { text: string; options: Options }) {
  const [shown, setShown] = useState(false);
  return shown ? <span className="spoiler shown">{inline(text, options)}</span>
    : <button type="button" className="spoiler" aria-label="Spoiler. Select to reveal." onClick={() => setShown(true)}>{text}</button>;
}
