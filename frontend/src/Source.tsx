import hljs from "highlight.js/lib/common";
import "highlight.js/styles/github-dark.css";
export default function Source({ text, path }: { text: string; path: string }) {
  const ext = path.split(".").pop() || "";
  const numbered = text
    .split("\n")
    .map((_, i) => i + 1)
    .join("\n");
  return (
    <pre className="hljs flex">
      <span className="select-none mr-6 text-slate-400">{numbered}</span>
      {hljs.getLanguage(ext) && text.length < 100000 ? (
        <span
          dangerouslySetInnerHTML={{
            __html: hljs.highlight(text, {
              language: ext,
              ignoreIllegals: true,
            }).value,
          }}
        />
      ) : (
        <span>{text}</span>
      )}
    </pre>
  );
}
