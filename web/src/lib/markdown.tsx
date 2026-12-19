import { Fragment, type ReactNode } from "react";

// A small Markdown reader for the Terms of Service and the Privacy Policy: headings, paragraphs,
// lists, links and bold — what a legal text needs, with no library. Text is never read as HTML.

/** Inline text: [links](https://…) and **bold**. */
function inline(text: string): ReactNode[] {
  const out: ReactNode[] = [];
  const pattern = /\[([^\]]+)\]\(([^)\s]+)\)|\*\*([^*]+)\*\*/g;
  let last = 0;
  for (const m of text.matchAll(pattern)) {
    if (m.index > last) {
      out.push(text.slice(last, m.index));
    }
    const [, label, href, bold] = m;
    if (label !== undefined && href !== undefined) {
      // Only web and mail links and the site's own pages: nothing that runs script.
      out.push(
        /^(https?:|mailto:|\/(?!\/))/.test(href) ? (
          <a key={m.index} href={href} className="text-accent-text">
            {label}
          </a>
        ) : (
          label
        ),
      );
    } else {
      out.push(<strong key={m.index}>{bold}</strong>);
    }
    last = m.index + m[0].length;
  }
  if (last < text.length) {
    out.push(text.slice(last));
  }
  return out;
}

type Block =
  | { kind: "heading"; level: number; text: string }
  | { kind: "paragraph"; text: string }
  | { kind: "list"; items: string[] };

/** The blocks of a Markdown text, split by blank lines. */
export function blocks(markdown: string): Block[] {
  const out: Block[] = [];
  for (const chunk of markdown.replace(/\r\n/g, "\n").split(/\n\s*\n/)) {
    const lines = chunk.split("\n").filter((l) => l.trim() !== "");
    let paragraph: string[] = [];
    let list: string[] = [];
    const flush = () => {
      if (paragraph.length > 0) {
        out.push({ kind: "paragraph", text: paragraph.join(" ") });
        paragraph = [];
      }
      if (list.length > 0) {
        out.push({ kind: "list", items: list });
        list = [];
      }
    };
    for (const line of lines) {
      const heading = /^(#{1,3})\s+(.*)$/.exec(line.trim());
      const item = /^[-*]\s+(.*)$/.exec(line.trim());
      if (heading?.[1] !== undefined && heading[2] !== undefined) {
        flush();
        out.push({
          kind: "heading",
          level: heading[1].length,
          text: heading[2],
        });
      } else if (item?.[1] !== undefined) {
        if (paragraph.length > 0) {
          flush();
        }
        list.push(item[1]);
      } else if (list.length > 0 && /^\s/.test(line)) {
        // A continued list item.
        list[list.length - 1] += " " + line.trim();
      } else {
        if (list.length > 0) {
          flush();
        }
        paragraph.push(line.trim());
      }
    }
    flush();
  }
  return out;
}

/**
 * A Markdown text as reading text, as the Terms mock-up gives it: headings 18 px semibold (h2),
 * body 16 px with line height 1.6, which no token of design.md names.
 */
export function Markdown({ text }: { text: string }) {
  return (
    <div className="flex flex-col gap-4 text-base leading-[1.6] text-text-secondary">
      {blocks(text).map((b, i) => (
        <Fragment key={i}>
          {b.kind === "heading" && (
            <h2 className="mt-6 text-h2 text-text-primary">{inline(b.text)}</h2>
          )}
          {b.kind === "paragraph" && <p>{inline(b.text)}</p>}
          {b.kind === "list" && (
            <ul className="list-disc pl-6">
              {b.items.map((item, j) => (
                <li key={j}>{inline(item)}</li>
              ))}
            </ul>
          )}
        </Fragment>
      ))}
    </div>
  );
}
