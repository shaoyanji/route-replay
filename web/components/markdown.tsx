import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { resolveRepoLink } from "@/lib/docs";

const slug = (s: string) =>
  s
    .toLowerCase()
    .replace(/[^a-z0-9\s-]/g, "")
    .trim()
    .replace(/\s+/g, "-");

const text = (children: React.ReactNode): string =>
  typeof children === "string" ? children : Array.isArray(children) ? children.map(text).join("") : "";

export function Markdown({ source, file, shiftHeadings = 0 }: { source: string; file: string; shiftHeadings?: number }) {
  const h = (level: number) => {
    const Tag = `h${Math.min(6, level + shiftHeadings)}` as "h2";
    function Heading({ children }: { children?: React.ReactNode }) {
      return <Tag id={slug(text(children))}>{children}</Tag>;
    }
    return Heading;
  };
  return (
    <div className="md">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          h1: h(1),
          h2: h(2),
          h3: h(3),
          h4: h(4),
          a: ({ href, children }) => <a href={href ? resolveRepoLink(href, file) : undefined}>{children}</a>,
          pre: ({ children }) => <pre tabIndex={0}>{children}</pre>,
          table: ({ children }) => (
            <table tabIndex={0}>{children}</table>
          ),
        }}
      >
        {source}
      </ReactMarkdown>
    </div>
  );
}
