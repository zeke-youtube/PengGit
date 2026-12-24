import { useContext, useState } from "react";
import { Link, useParams } from "react-router-dom";
import {
  BookOpen,
  Code,
  CircleDot,
  GitPullRequest,
  Settings,
  Star,
  GitBranch,
  FileText,
  History,
  Folder,
  Download,
  ShieldCheck,
  Info,
} from "lucide-react";
import Markdown from "react-markdown";
import gfm from "remark-gfm";
import {
  Account,
  Loading,
  useData,
  Form,
  Field,
  CopyText,
  Terminal,
  Action,
  t,
  post,
  enc,
  size,
  date,
  avatar,
  type Repo,
} from "./core";
import { Metadata, Members } from "./Account";
import { lazy, Suspense } from "react";
const Source = lazy(() => import("./Source"));
type Commit = {
  sha: string;
  parents: string[];
  author: string;
  date: string;
  message: string;
};
type View = {
  ref: string;
  sha: string;
  branches: string[];
  tags: string[];
  entries: { name: string; type: string; size: number }[];
  commits: Commit[];
  readme: string;
  content: string;
  binary: boolean;
  size: number;
  large: boolean;
  files: string[];
  diff: string;
  added: number;
  removed: number;
  languages: Record<string, number>;
};
type Thread = {
  id: number;
  title: string;
  body: string;
  label: string;
  assignee: string;
  base: string;
  head: string;
  closed: boolean;
  approvals: { author: string; sha: string }[];
  comments: { author: string; body: string }[];
  author: string;
};
function Md({ children }: { children: string }) {
  return (
    <div className="markdown">
      <Markdown
        skipHtml
        remarkPlugins={[gfm]}
        disallowedElements={["img", "input"]}
      >
        {children}
      </Markdown>
    </div>
  );
}
function Diff({ url }: { url: string }) {
  const { val: d, error } = useData<View>(url);
  if (!d) return <Loading error={error} />;
  return (
    <>
      <p>
        {d.files?.join(" · ")} (+{d.added} −{d.removed})
      </p>
      <pre>
        {d.diff?.split("\n").map((l, i) => (
          <div
            key={i}
            className={l[0] === "+" ? "added" : l[0] === "-" ? "removed" : ""}
          >
            {l}
          </div>
        ))}
      </pre>
    </>
  );
}
function Discussions({
  url,
  pulls,
  repo,
}: {
  url: string;
  pulls: boolean;
  repo: Repo;
}) {
  const { val, error } = useData<Thread[]>(url);
  const me = useContext(Account);
  const [expanded, setExpanded] = useState<Record<number, boolean>>({});
  const manager = ["admin", "owner", "write"].includes(repo.role);
  const body = (
    <label>
      {t("Message")}
      <textarea name="body" required />
    </label>
  );
  if (!val) return <Loading error={error} />;
  return (
    <main className="wrap section prose">
      {me && (
        <details>
          <summary>{t(pulls ? "New pull request" : "New issue")}</summary>
          <Form title="Submit" onSave={(f) => post(url, f)}>
            <Field name="title" label="Title" required />
            {body}
            {pulls ? (
              <>
                <Field name="head" label="Source branch" required />
                <Field
                  name="base"
                  label="Target branch"
                  defaultValue={repo.branch}
                  required
                />
              </>
            ) : (
              manager && (
                <>
                  <Field name="label" label="Label" />
                  <Field name="assignee" label="Assignee" />
                </>
              )
            )}
          </Form>
        </details>
      )}
      {!val.length && <p>{t("No discussions yet.")}</p>}
      {val.map((d) => (
        <details
          key={d.id}
          onToggle={(e) => {
            const open = e.currentTarget.open;
            setExpanded((state) => ({ ...state, [d.id]: open }));
          }}
        >
          <summary>
            #{d.id} {d.title} · {t(d.closed ? "Closed" : "Open")}
          </summary>
          <p>
            {d.author} · {d.label} {d.assignee}
          </p>
          <Md>{d.body}</Md>
          {pulls && (
            <>
              <p>
                {d.head} → {d.base}
              </p>
              {d.approvals?.map(({ author, sha }) => (
                <p key={author + sha}>
                  <ShieldCheck className="inline" /> {author} ·{" "}
                  {t("Approved commit")} <code>{sha}</code>
                </p>
              ))}
              {expanded[d.id] && (
                <Diff
                  url={
                    url.slice(0, -5) +
                    "compare?base=" +
                    enc(d.base) +
                    "&ref=" +
                    enc(d.head)
                  }
                />
              )}
              <p>{t("Merge locally using Git.")}</p>
            </>
          )}
          {d.comments?.map((c, i) => (
            <div className="panel pad my-3" key={i}>
              <b>{c.author}</b>
              <Md>{c.body}</Md>
            </div>
          ))}
          {manager && !pulls && (
            <Form
              title="Save changes"
              onSave={(f) => post(url, { ...f, id: d.id, action: "assign" })}
            >
              <Field
                name="assignee"
                label="Assignee"
                defaultValue={d.assignee}
              />
              <Field name="label" label="Label" defaultValue={d.label} />
            </Form>
          )}
          {me && (
            <>
              <Form
                title="Comment"
                onSave={(f) =>
                  post(url, { id: d.id, action: "comment", body: f.body })
                }
              >
                {body}
              </Form>
              <div className="row">
                {pulls && !d.closed && manager && me.name !== d.author && (
                  <Action path={url} data={{ id: d.id, action: "approve" }}>
                    {t("Approve")}
                  </Action>
                )}
                {(d.author === me.name ||
                  ["admin", "owner", "write"].includes(repo.role)) && (
                  <Action
                    path={url}
                    data={{ id: d.id, action: d.closed ? "open" : "close" }}
                  >
                    {t(d.closed ? "Reopen" : "Close")}
                  </Action>
                )}
              </div>
            </>
          )}
        </details>
      ))}
    </main>
  );
}
const pathString = (parts: string[]) =>
  parts.length ? "/" + parts.map(enc).join("/") : "";
function Browse({
  repo: r,
  base,
  view,
}: {
  repo: Repo;
  base: string;
  view: string;
}) {
  const api = "/repos" + base;
  let segments: string[];
  try {
    segments = location.pathname.split("/").slice(4).map(decodeURIComponent);
  } catch {
    segments = [];
  }
  const [selected, ...parts] = segments;
  const path = parts.join("/");
  const skip = Number(new URLSearchParams(location.search).get("skip")) || 0;
  const query =
    "?" +
    new URLSearchParams({ ref: selected || "", path, skip: String(skip) });
  const action = ["tags", "branches"].includes(view) ? "refs" : view;
  const { val: v, error } = useData<View>(api + "/" + action + query);
  const [image, setImage] = useState("");
  if (!v) return <Loading error={error} />;
  const ref = v.ref || r.branch;
  const tree = base + "/tree/" + enc(ref),
    commits = base + "/commits/" + enc(ref);
  const clone = location.origin + base + ".git";
  const latest = v.commits?.[0];
  const raw = "/api" + api + "/raw" + query;
  const langs = Object.entries(v.languages || {}).sort((a, b) => b[1] - a[1]);
  const summary = (c: Commit) => (
    <Link key={c.sha} to={base + "/commit/" + c.sha} className="line summary">
      <b>{c.author}</b>
      <span className="grow truncate">{c.message.split("\n")[0]}</span>
      <code>{c.sha.slice(0, 8)}</code>
      <small>{date(c.date)}</small>
    </Link>
  );
  if (action === "refs")
    return (
      <main className="wrap section">
        <h1>{t(view === "branches" ? "Branches" : "Tags")}</h1>
        {(view === "branches" ? v.branches : v.tags)?.map((name) => (
          <Link
            key={name}
            className="line"
            to={
              base +
              "/tree/" +
              enc(view === "tags" ? "refs/tags/" + name : name)
            }
          >
            {name}
          </Link>
        ))}
      </main>
    );
  if (view === "commit" || view === "commits")
    return (
      <main className="wrap section">
        <h1>{t(view === "commit" ? "Commit" : "Commit history")}</h1>
        {path || ref}
        {v.commits?.map((c) => (
          <div className="panel my-4" key={c.sha}>
            {summary(c)}
            <div className="pad">
              <code>{c.sha}</code>
              <CopyText text={c.sha} />
              {c.parents?.map((p) => (
                <Link className="block" key={p} to={base + "/commit/" + p}>
                  {t("Parent")} {p}
                </Link>
              ))}
              <p className="whitespace-pre-wrap">{c.message}</p>
            </div>
          </div>
        ))}
        {view === "commit" ? (
          <Diff url={api + "/commit" + query} />
        ) : (
          <div className="row">
            {skip > 0 && (
              <Link to={"?skip=" + Math.max(0, skip - 100)}>{t("Newer")}</Link>
            )}
            {v.commits?.length === 100 && (
              <Link to={"?skip=" + (skip + 100)}>{t("Older")}</Link>
            )}
          </div>
        )}
      </main>
    );
  return (
    <main className="wrap section split">
      <div>
        <div className="row mb-5 refs">
          <GitBranch />
          <select
            aria-label={t("Branch")}
            value={ref}
            onChange={(e) =>
              location.assign(base + "/tree/" + enc(e.target.value))
            }
          >
            {!v.branches?.includes(ref) && <option>{ref}</option>}
            {v.branches?.map((n) => (
              <option key={n}>{n}</option>
            ))}
            <optgroup label={t("Tags")}>
              {v.tags?.map((n) => (
                <option key={n} value={"refs/tags/" + n}>
                  {n}
                </option>
              ))}
            </optgroup>
          </select>
          <Link className="row" to={commits + pathString(parts)}>
            <History />
            {t("History")}
          </Link>
          <details className="clone ml-auto">
            <summary className="btn">
              <Download />
              {t("Code")}
            </summary>
            <div className="panel pad">
              <b>HTTPS</b>
              <div className="row">
                <input aria-label="HTTPS" readOnly value={clone} />
                <CopyText text={clone} />
              </div>
              {v.sha && (
                <a className="btn" href={"/api" + api + "/zip?ref=" + enc(ref)}>
                  {t("Download ZIP")}
                </a>
              )}
            </div>
          </details>
        </div>
        {parts.length > 0 && (
          <div className="row mb-4">
            <Link to={tree}>{r.name}</Link>
            {parts.map((s, i) => (
              <Link
                key={i}
                to={
                  i === parts.length - 1
                    ? location.pathname
                    : tree + pathString(parts.slice(0, i + 1))
                }
              >
                / {s}
              </Link>
            ))}
          </div>
        )}
        {!v.sha ? (
          <div className="panel pad">
            <h2>{t("Push your first commit")}</h2>
            <p>{t("Run in an existing local repository.")}</p>
            <Terminal
              text={
                "git remote add origin " +
                clone +
                "\ngit push -u origin HEAD:refs/heads/" +
                "'" +
                r.branch.replaceAll("'", "'\\''") +
                "'"
              }
            />
          </div>
        ) : (
          <div className="panel">
            {latest && summary(latest)}
            {view === "blob" ? (
              <>
                <div className="row pad">
                  {size(v.size)}
                  <Link to={base + "/blob/" + v.sha + pathString(parts)}>
                    {t("Permalink")}
                  </Link>
                  <a className="btn" href={raw} download={parts.at(-1)}>
                    {t("Raw")}
                  </a>
                  {!v.large && !v.binary && <CopyText text={v.content} />}
                </div>
                {v.large || v.binary ? (
                  <div className="pad">
                    {t(v.large ? "Large file" : "Binary file")}
                    {!v.large &&
                      /\.(png|jpg|jpeg|gif|webp)$/i.test(path) &&
                      (image ? (
                        <img src={image} alt={path} />
                      ) : (
                        <button
                          onClick={async () => {
                            const blob = await (await fetch(raw)).blob();
                            const reader = new FileReader();
                            reader.onload = () =>
                              setImage(
                                String(reader.result).replace(
                                  /^data:[^;]+/,
                                  "data:image/" + path.split(".").pop(),
                                ),
                              );
                            reader.readAsDataURL(blob);
                          }}
                        >
                          {t("Preview")}
                        </button>
                      ))}
                  </div>
                ) : (
                  <>
                    <Suspense fallback={<Loading />}>
                      <Source text={v.content} path={path} />
                    </Suspense>
                    {/\.md$/i.test(path) && <Md>{v.content}</Md>}
                  </>
                )}
              </>
            ) : (
              v.entries?.map((f) => (
                <Link
                  key={f.name}
                  className="line"
                  to={
                    base +
                    "/" +
                    (f.type === "tree" ? "tree" : "blob") +
                    "/" +
                    enc(ref) +
                    pathString([...parts, f.name])
                  }
                >
                  {f.type === "tree" ? (
                    <Folder className="blue" fill="currentColor" />
                  ) : (
                    <FileText />
                  )}
                  {f.name}
                  <small className="ml-auto">
                    {f.type === "blob" && size(f.size)}
                  </small>
                </Link>
              ))
            )}
          </div>
        )}
        {v.readme && (
          <div className="panel mt-5">
            <h3 className="line summary">
              <BookOpen />
              README
            </h3>
            <Md>{v.readme}</Md>
          </div>
        )}
      </div>
      <aside>
        <div className="panel pad">
          <h3>{t("About")}</h3>
          <p>{r.description}</p>
          <p>{size(r.size)}</p>
          <Link to={base + "/branches"}>
            {v.branches?.length || 0} {t("Branches")}
          </Link>{" "}
          ·{" "}
          <Link to={base + "/tags"}>
            {v.tags?.length || 0} {t("Tags")}
          </Link>
          {langs.map(([lang, bytes]) => (
            <p key={lang}>
              {lang} · {size(bytes)}
            </p>
          ))}
        </div>
        <div className="notice">
          <h3 className="row">
            <Info />
            {t("Read-only source")}
          </h3>
          {t("To make changes, use Git on your computer.")}
        </div>
        <div className="notice green">
          <h3 className="row">
            <ShieldCheck />
            {t("Privacy first")}
          </h3>
          {t("No ads, tracking, or selling your data.")}
        </div>
        <details>
          <summary>{t("Report abuse")}</summary>
          <Form
            title="Submit"
            onSave={(f) => post("/report", { body: base + " " + f.body })}
          >
            <Field name="body" label="Reason" required />
          </Form>
        </details>
      </aside>
    </main>
  );
}
export default function Repository() {
  const { owner, name } = useParams();
  const base = "/" + enc(owner || "") + "/" + enc(name || ""),
    url = "/repos" + base;
  const { val: r, error } = useData<Repo>(url);
  const me = useContext(Account);
  const view = location.pathname.split("/")[3] || "tree";
  if (!r) return <Loading error={error} />;
  const admin = ["owner", "admin"].includes(r.role),
    issues = ["issues", "pulls"].includes(view);
  return (
    <>
      <div className="repo">
        <div className="wrap">
          <div className="row">
            <img width="39" src={avatar} alt="" />
            <h2>
              <Link to={"/" + r.owner}>{r.owner}</Link> / {r.name}
            </h2>
            <span className="badge">{t(r.private ? "Private" : "Public")}</span>
            <div className="ml-auto">
              {me ? (
                <Action path={url + "/star"}>
                  <Star fill={r.starred ? "currentColor" : "none"} />
                  {r.stars}
                </Action>
              ) : (
                <Link to="/login">
                  <Star className="inline" /> {r.stars}
                </Link>
              )}
            </div>
          </div>
          <p>{r.description}</p>
          <div className="tabs">
            {[
              Code,
              CircleDot,
              GitPullRequest,
              ...(admin ? [Settings] : []),
            ].map((Icon, i) => {
              const l = ["", "issues", "pulls", "settings"][i];
              return (
                <Link
                  key={l}
                  className={
                    (l ? view === l : !issues && view !== "settings")
                      ? "active"
                      : ""
                  }
                  to={base + (i ? "/" + l : "")}
                >
                  <Icon />
                  {t(["Code", "Issues", "Pull requests", "Settings"][i])}
                </Link>
              );
            })}
          </div>
        </div>
      </div>
      {view === "settings" ? (
        admin ? (
          <main className="wrap section prose">
            <h2>{t("Repository settings")}</h2>
            <Form
              title="Save changes"
              onSave={(f) =>
                post(
                  url + "/settings",
                  { ...f, private: f.private === "true" },
                  "/" + r.owner + "/" + enc(f.name),
                )
              }
            >
              <Field
                name="name"
                label="Repository name"
                required
                defaultValue={r.name}
              />
              <Metadata repo={r} />
            </Form>
            <Members path={url + "/members"} />
            {r.role === "owner" && (
              <details>
                <summary className="danger">{t("Delete repository")}</summary>
                <Form
                  title="Delete repository"
                  danger
                  onSave={(f) => post(url + "/delete", f, "/dashboard")}
                >
                  <Field
                    name="confirm"
                    label="Confirm repository name"
                    required
                  />
                </Form>
              </details>
            )}
          </main>
        ) : (
          <Loading error={403} />
        )
      ) : issues ? (
        <Discussions repo={r} url={url + "/" + view} pulls={view === "pulls"} />
      ) : ["tree", "blob", "commits", "commit", "branches", "tags"].includes(
          view,
        ) ? (
        <Browse base={base} view={view} repo={r} />
      ) : (
        <Loading error={404} />
      )}
    </>
  );
}
