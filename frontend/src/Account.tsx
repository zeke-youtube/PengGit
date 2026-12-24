import { useState, useContext } from "react";
import { Link, useParams } from "react-router-dom";
import { Star, BookMarked, Plus, Search, ShieldCheck } from "lucide-react";
import {
  post,
  Form,
  Field,
  Account,
  date,
  avatar,
  t,
  api,
  logo,
  useData,
  Loading,
  go,
  size,
  Action,
  CopyText,
  type Repo,
} from "./core";

export function returnPath() {
  const path = new URLSearchParams(location.search).get("next") || "";
  return /^\/(?![\/\\\s])/.test(path) &&
    new URL(path, location.origin).origin === location.origin
    ? path
    : "";
}
export function authLink(path: string) {
  const next = returnPath();
  return next ? path + "?next=" + encodeURIComponent(next) : path;
}
export function Auth({ action: a }: { action: string }) {
  const [sent, set] = useState(false);
  const params = new URLSearchParams(location.search);
  const title = (
    {
      register: "Create account",
      login: "Sign in",
      forgot: "Send reset link",
      reset: "Reset password",
      verify: "Verify email",
    } as Record<string, string>
  )[a];
  const next = returnPath();
  return (
    <div className="auth">
      <div className="panel pad">
        <img width="66" src={logo} alt="PengGit" />
        <h2>{t(a === "login" ? "Welcome to PengGit" : title)}</h2>
        {sent ? (
          <p>{t("Check your email for a reset link.")}</p>
        ) : (
          <Form
            title={title}
            onSave={async (f) => {
              await api("/" + a, { ...f, token: params.get("token") || "" });
              if (a === "forgot") set(true);
              else
                go(a === "reset" ? authLink("/login") : next || "/dashboard");
            }}
          >
            {["register", "login"].includes(a) && (
              <Field
                name="name"
                label={a === "login" ? "Username or email" : "Username"}
                autoComplete="username"
                required
              />
            )}
            {["register", "forgot"].includes(a) && (
              <Field
                name="email"
                label="Email address"
                type="email"
                autoComplete="email"
                required
              />
            )}
            {!["verify", "forgot"].includes(a) && (
              <Field
                name="password"
                label={
                  a === "login"
                    ? "Password"
                    : "Password (at least 12 characters)"
                }
                type="password"
                autoComplete={
                  a === "login" ? "current-password" : "new-password"
                }
                required
              />
            )}
            {a === "login" && (
              <>
                <Field
                  name="code"
                  label="Two-factor code (if enabled)"
                  autoComplete="one-time-code"
                />
                <Link to={authLink("/forgot")}>{t("Forgot password?")}</Link>
              </>
            )}
          </Form>
        )}
        <Link
          className="btn mt-4"
          to={authLink(a === "login" ? "/register" : "/login")}
        >
          {t(a === "login" ? "Create account" : "Sign in")}
        </Link>
      </div>
    </div>
  );
}
type Org = { name: string; role: string };
export function Members({ path }: { path: string }) {
  const { val, error } = useData<(Org & { pending: boolean })[]>(path);
  if (!val) return <Loading error={error} />;
  return (
    <>
      <h3>{t("Members")}</h3>
      {val.map((m) => (
        <div className="row my-3" key={m.name}>
          {m.name} · {t(m.role)} {m.pending && t("Pending")}
          {m.role !== "owner" && (
            <Action
              path={path}
              data={{ name: m.name, role: "" }}
              confirmText={t("Remove member?")}
            >
              {t("Remove")}
            </Action>
          )}
        </div>
      ))}
      <Form title="Invite" onSave={(f) => post(path, f)}>
        <Field name="name" label="Username" required />
        <label>
          {t("Role")}
          <select name="role">
            {["read", "write", "admin"].map((r) => (
              <option key={r} value={r}>
                {t(r)}
              </option>
            ))}
          </select>
        </label>
      </Form>
    </>
  );
}
function List({ repos }: { repos: Repo[] }) {
  const [query, set] = useState("");
  const matches = repos.filter((r) =>
    (r.owner + "/" + r.name + " " + r.description)
      .toLowerCase()
      .includes(query.toLowerCase()),
  );
  return (
    <>
      <label className="search">
        <Search />
        <input
          type="search"
          placeholder={t("Search repositories")}
          aria-label={t("Search repositories")}
          onChange={(e) => set(e.target.value)}
        />
      </label>
      <div className="panel">
        {matches.map((r) => (
          <Link className="line" key={r.id} to={"/" + r.owner + "/" + r.name}>
            <BookMarked />
            <div className="grow">
              <b className="blue">
                {r.owner}/{r.name}
              </b>
              <p>{r.description}</p>
            </div>
            <span className="badge">{t(r.private ? "Private" : "Public")}</span>
            <Star />
            {r.stars}
          </Link>
        ))}
        {!matches.length && (
          <div className="pad text-center">
            <img
              className="mx-auto"
              width="90"
              src="/assets/branding/mascot.png"
              alt=""
            />
            <p>{t("No repositories here yet.")}</p>
          </div>
        )}
      </div>
    </>
  );
}
export function Profile() {
  const name = encodeURIComponent(useParams().owner || "");
  const { val, error } = useData<{
    name: string;
    bio: string;
    avatar?: string;
  }>("/users/" + name);
  const repos = useData<Repo[]>("/explore");
  if (!val) return <Loading error={error} />;
  return (
    <main className="wrap section">
      <img width="72" src={val.avatar || avatar} alt="" />
      <h1>{val.name}</h1>
      <p>{val.bio}</p>
      <List repos={repos.val?.filter((r) => r.owner === name) || []} />
    </main>
  );
}
export function Dashboard({ explore = false }) {
  const me = useContext(Account);
  const { val, error } = useData<Repo[]>(explore ? "/explore" : "/repos");
  const orgs = useData<Org[]>(explore ? "" : "/orgs");
  const usage = useData<{ used: number; limit: number }>(
    explore ? "" : "/usage",
  );
  const recent = useData<Repo[]>(explore ? "" : "/recent");
  const activity = useData<string[]>(explore ? "" : "/activity");
  const inbox = useData<{ text: string; path: string }[]>(
    explore ? "" : "/inbox",
  );
  const [tab, set] = useState(0);
  if (!val) return <Loading error={error} />;
  const own = val.filter((r) => r.owner === me?.name);
  return (
    <main className="wrap section">
      <div className="row justify-between mb-6">
        <h1>{t(explore ? "Explore repositories" : "Dashboard")}</h1>
        {me && (
          <Link className="btn primary" to="/new">
            <Plus />
            {t("Create repository")}
          </Link>
        )}
      </div>
      {explore ? (
        <List repos={val} />
      ) : (
        <div className="split">
          <div>
            {!me?.verified && (
              <p className="notice">
                {t("Check your email to verify your account.")}{" "}
                <Action path="/resend">{t("Resend")}</Action>
              </p>
            )}
            <div className="tabs">
              {["All", "Owned", "Shared", "Starred", "Recent"].map((l, i) => (
                <button
                  className={i === tab ? "active" : ""}
                  key={l}
                  onClick={() => set(i)}
                >
                  {t(l)}
                </button>
              ))}
            </div>
            <List
              repos={
                [
                  val,
                  own,
                  val.filter((r) => !own.includes(r) && r.role),
                  val.filter((r) => r.starred),
                  recent.val || [],
                ][tab]
              }
            />
            <h2>{t("Recent activity")}</h2>
            {activity.val?.length ? (
              activity.val.map((a, i) => (
                <p key={i}>
                  {a.replace(
                    /[0-9a-f]{64}/g,
                    (id) =>
                      val.find((r) => r.id === id)?.name || id.slice(0, 8),
                  )}
                </p>
              ))
            ) : (
              <p>{t("All caught up.")}</p>
            )}
          </div>
          <aside>
            <div className="panel pad">
              <Link className="row" to={"/" + me?.name}>
                <img width="34" src={avatar} alt="" />
                {me?.name}
              </Link>
              <p>
                {t("Storage used")} ·{" "}
                {usage.val
                  ? size(usage.val.used) + " / " + size(usage.val.limit)
                  : "—"}
              </p>
              <Link to="/settings">{t("Settings")}</Link>
            </div>
            <div id="inbox" className="panel pad">
              <h3>{t("Notifications")}</h3>
              {inbox.val?.length ? (
                inbox.val.map((n, i) => (
                  <div key={i}>
                    <p>{n.text}</p>
                    {n.path && (
                      <Action
                        path={n.path.slice(4)}
                        data={{ action: "accept" }}
                      >
                        {t("Accept")}
                      </Action>
                    )}
                  </div>
                ))
              ) : (
                <p>{t("All caught up.")}</p>
              )}
            </div>
            <div className="panel pad">
              <h3>{t("Organizations")}</h3>
              {orgs.val?.map((o) => (
                <details key={o.name}>
                  <summary>
                    {o.name} · {t(o.role)}
                  </summary>
                  {["admin", "owner"].includes(o.role) && (
                    <Members path={"/orgs/" + o.name + "/members"} />
                  )}
                  {o.role === "owner" && (
                    <details>
                      <summary className="danger">
                        {t("Delete organization")}
                      </summary>
                      <Form
                        title="Delete organization"
                        danger
                        onSave={(f) =>
                          post("/orgs/" + o.name + "/delete", {
                            confirm: f.confirm,
                          })
                        }
                      >
                        <Field
                          name="confirm"
                          label="Confirm organization name"
                          pattern={o.name}
                          required
                        />
                      </Form>
                    </details>
                  )}
                </details>
              ))}
              <Form
                title="Create organization"
                onSave={(f) => post("/orgs", f)}
              >
                <Field name="name" label="Organization name" required />
              </Form>
            </div>
          </aside>
        </div>
      )}
    </main>
  );
}
export function Create() {
  const me = useContext(Account)!;
  const orgs = useData<Org[]>("/orgs");
  return (
    <main className="wrap section prose">
      <h1>{t("Create repository")}</h1>
      <p>
        {t("Start with an empty repository. Push your first commit using Git.")}
      </p>
      <Form
        title="Create repository"
        onSave={async (f) => {
          const r = await api("/repos", {
            ...f,
            private: f.private === "true",
          });
          go("/" + r.owner + "/" + r.name);
        }}
      >
        <label>
          {t("Owner")}
          <select name="owner">
            {[
              me.name,
              ...(orgs.val || [])
                .filter((o) => ["admin", "owner"].includes(o.role))
                .map((o) => o.name),
            ].map((n) => (
              <option key={n}>{n}</option>
            ))}
          </select>
        </label>
        <Field name="name" label="Repository name" required />
        <Metadata />
      </Form>
    </main>
  );
}
export function Metadata({ repo }: { repo?: Repo }) {
  return (
    <>
      <Field
        name="description"
        label="Description"
        defaultValue={repo?.description}
      />
      <label>
        {t("Visibility")}
        <select name="private" defaultValue={String(repo?.private ?? true)}>
          <option value="true">{t("Private")}</option>
          <option value="false">{t("Public")}</option>
        </select>
      </label>
      {!repo && (
        <Field
          name="branch"
          label="Default branch"
          defaultValue="main"
          required
        />
      )}
    </>
  );
}
function Tokens() {
  const repos = useData<Repo[]>("/repos");
  const tokens = useData<
    {
      name: string;
      id: string;
      scope: string;
      expires: number;
      last: number;
    }[]
  >("/tokens");
  const [secret, set] = useState("");
  return (
    <>
      <h2>{t("Personal access tokens")}</h2>
      {secret ? (
        <div className="notice">
          <p>{t("Save this token now. It appears only once.")}</p>
          <code>{secret}</code>
          <CopyText text={secret} />
          <button onClick={() => location.reload()}>{t("Done")}</button>
        </div>
      ) : (
        <Form
          title="Generate token"
          onSave={async (f) =>
            set((await api("/tokens", { ...f, days: +f.days })).token)
          }
        >
          <Field name="name" label="Token name" required />
          <label>
            {t("Access")}
            <select name="scope">
              <option value="read">{t("Read")}</option>
              <option value="write">{t("Read and write")}</option>
            </select>
          </label>
          <label>
            {t("Repository")}
            <select name="repo">
              <option value="">{t("All repositories")}</option>
              {repos.val?.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.owner}/{r.name}
                </option>
              ))}
            </select>
          </label>
          <Field
            name="days"
            label="Expires in days"
            type="number"
            defaultValue={30}
            min={1}
            max={365}
            required
          />
        </Form>
      )}
      {tokens.val?.map((x) => (
        <div className="line" key={x.id}>
          <div className="grow">
            {x.name} · {t(x.scope)}
            <p>
              {t("Expires")} {date(x.expires)} · {t("Last used")} {date(x.last)}
            </p>
          </div>
          <Action path="/revoke" data={{ id: x.id }} confirmText={t("Revoke?")}>
            {t("Revoke")}
          </Action>
        </div>
      ))}
    </>
  );
}
export function SettingsPage() {
  const me = useContext(Account)!;
  const prefs = JSON.parse(me.prefs || "{}");
  const [pic, picture] = useState(prefs.avatar || "");
  const sessions =
    useData<{ id: string; current: boolean; last: number }[]>("/sessions");
  const [secret, set] = useState(""),
    [codes, save] = useState<string[]>([]);
  const tab = location.hash;
  return (
    <main className="wrap section prose">
      <div className="row justify-between">
        <h1>{t("Settings")}</h1>
        <button onClick={() => post("/logout", {}, "/")}>
          {t("Sign out")}
        </button>
      </div>
      <div className="tabs">
        {["Profile", "Security", "Tokens"].map((s, i) => (
          <Link
            key={s}
            className={tab === ["", "#security", "#tokens"][i] ? "active" : ""}
            to={"/settings" + ["", "#security", "#tokens"][i]}
          >
            {t(s)}
          </Link>
        ))}
      </div>
      {tab === "#tokens" ? (
        <Tokens />
      ) : tab === "#security" ? (
        <>
          <h2>{t("Sessions")}</h2>
          {sessions.val?.map((s) => (
            <div key={s.id} className="line">
              {s.current ? t("Current") : ""} {date(s.last)}
              <Action path="/sessions" data={{ id: s.id }}>
                {t("Revoke")}
              </Action>
            </div>
          ))}
          <h2>{t("Two-factor authentication")}</h2>
          {codes.length ? (
            <pre>{codes.join("\n")}</pre>
          ) : (
            <Form
              title={me.totp ? "Disable" : "Enable"}
              onSave={async (f) => {
                const r = await api("/totp", f);
                if (r.secret) set(r.secret);
                else if (r.recovery) save(r.recovery);
                else location.reload();
              }}
            >
              <Field
                type="password"
                name="password"
                label="Password"
                required
              />
              {secret && <code>{secret}</code>}
              {(secret || me.totp) && (
                <Field name="code" label="Authenticator code" required />
              )}
            </Form>
          )}
          <details>
            <summary className="danger">{t("Delete account")}</summary>
            <Form
              danger
              title="Delete account"
              onSave={(f) => post("/delete", f, "/")}
            >
              <Field name="confirm" label="Confirm username" required />
              <Field
                type="password"
                name="password"
                label="Password"
                required
              />
              {me.totp && <Field name="code" label="Authenticator code" />}
            </Form>
          </details>
        </>
      ) : (
        <>
          <p>
            {me.name} · {me.email}{" "}
            {me.verified && <ShieldCheck className="inline" />}
          </p>
          <Form
            title="Save changes"
            onSave={(f) =>
              post("/profile", {
                bio: f.bio,
                prefs: JSON.stringify({
                  ...prefs,
                  theme: f.theme,
                  language: f.language,
                  zone: f.zone,
                  private: f.private === "on",
                  notifications: f.notifications === "on",
                  avatar: pic,
                }),
              })
            }
          >
            <div className="row">
              <img
                width="60"
                className="rounded-full"
                alt=""
                src={pic || avatar}
              />
              <label>
                {t("Profile picture")}
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  onChange={async (e) => {
                    const f = e.target.files?.[0];
                    if (!f) return;
                    try {
                      if (
                        f.size > 5e6 ||
                        !["image/png", "image/jpeg", "image/webp"].includes(
                          f.type,
                        )
                      )
                        throw Error();
                      const im = await createImageBitmap(f);
                      const c = document.createElement("canvas");
                      c.width = c.height = 112;
                      const side = Math.min(im.width, im.height);
                      c.getContext("2d")!.drawImage(
                        im,
                        (im.width - side) / 2,
                        (im.height - side) / 2,
                        side,
                        side,
                        0,
                        0,
                        112,
                        112,
                      );
                      picture(c.toDataURL());
                    } catch {
                      alert(t("Select a PNG, JPEG or WebP under 5 MB."));
                    }
                  }}
                />
              </label>
            </div>
            <label className="row">
              <input
                type="checkbox"
                name="private"
                defaultChecked={prefs.private}
              />
              {t("Private profile")}
            </label>
            <label className="row">
              <input
                type="checkbox"
                name="notifications"
                defaultChecked={prefs.notifications !== false}
              />
              {t("Notifications")}
            </label>
            <Field name="bio" label="Biography" defaultValue={me.bio} />
            <label>
              {t("Language")}
              <select name="language" defaultValue={localStorage.language}>
                <option value="en">English</option>
                <option value="zh-TW">繁體中文</option>
              </select>
            </label>
            <label>
              {t("Theme")}
              <select name="theme" defaultValue={localStorage.theme}>
                {["system", "light", "dark"].map((v) => (
                  <option key={v} value={v}>
                    {t(v)}
                  </option>
                ))}
              </select>
            </label>
            <label>
              {t("Time zone")}
              <select
                name="zone"
                defaultValue={
                  prefs.zone || Intl.DateTimeFormat().resolvedOptions().timeZone
                }
              >
                {["UTC", ...Intl.supportedValuesOf("timeZone")].map((z) => (
                  <option key={z}>{z}</option>
                ))}
              </select>
            </label>
          </Form>
        </>
      )}
    </main>
  );
}
export function Admin() {
  type Info = {
    users: { name: string; suspended: boolean; admin: boolean }[];
    repos: Repo[];
    audit: string[];
    git: string;
    registration: boolean;
    reports: string[];
    backup: string;
    limit: number;
  };
  const { val: d, error } = useData<Info>("/admin");
  if (!d) return <Loading error={error} />;
  return (
    <main className="wrap section">
      <h1>{t("Administration")}</h1>
      <p>
        Git · {d.git} · {t("Storage used")}{" "}
        {size((d.repos || []).reduce((s, r) => s + r.size, 0))} · {t("Backup")}{" "}
        {d.backup || t("No backup recorded")}
      </p>
      <div className="split">
        <div>
          <h2>{t("Users")}</h2>
          {d.users?.map((u) => (
            <div className="line" key={u.name}>
              {u.name}{" "}
              {u.admin ? (
                "Admin"
              ) : (
                <Action
                  path="/admin"
                  data={{
                    action: u.suspended ? "restore" : "suspend",
                    name: u.name,
                  }}
                  confirmText={u.name + "?"}
                >
                  {t(u.suspended ? "Restore" : "Suspend")}
                </Action>
              )}
            </div>
          ))}
          <h2>{t("Repositories")}</h2>
          {d.repos?.map((r) => (
            <p key={r.id}>
              {r.owner}/{r.name} · {size(r.size)}{" "}
              <button
                onClick={() => {
                  const answer = prompt(t("Confirm repository name"));
                  if (answer)
                    post("/admin", {
                      action: r.disabled ? "enable" : "disable",
                      id: r.id,
                      confirm: answer,
                    }).catch((e) => alert(e.message));
                }}
              >
                {t(r.disabled ? "Enable" : "Disable")}
              </button>
            </p>
          ))}
          <h2>{t("Reports")}</h2>
          {d.reports?.map((r, i) => (
            <p key={i}>{r}</p>
          ))}
        </div>
        <aside>
          <div className="panel pad">
            <Action
              path="/admin"
              data={{ action: "registration", value: d.registration ? 0 : 1 }}
            >
              {t(d.registration ? "Close registration" : "Open registration")}
            </Action>
            <Form
              title="Save changes"
              onSave={(f) =>
                post("/admin", { action: "limit", value: +f.value })
              }
            >
              <Field
                name="value"
                label="Requests per minute"
                type="number"
                defaultValue={d.limit}
              />
            </Form>
          </div>
          <h3>{t("Audit log")}</h3>
          {d.audit?.map((a, i) => (
            <p key={i}>{a}</p>
          ))}
        </aside>
      </div>
    </main>
  );
}
