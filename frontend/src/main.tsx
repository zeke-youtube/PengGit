import { createRoot } from "react-dom/client";
import { useContext, useState, useEffect } from "react";
import {
  BrowserRouter,
  Routes,
  Route,
  Link,
  NavLink,
  useLocation,
} from "react-router-dom";
import {
  ArrowRight,
  BookMarked,
  LockKeyhole,
  ShieldCheck,
  Users,
  Menu,
  X,
  Compass,
  Folder,
  FileText,
  Sun,
  Moon,
  Monitor,
  GitBranch,
  Star,
  Settings,
  Bell,
  Globe2,
  Code,
  CircleDot,
  GitPullRequest,
  GitFork,
} from "lucide-react";
import "@fontsource-variable/inter/index.css";
import "./style.css";
import {
  Account,
  t,
  avatar,
  logo,
  useData,
  Terminal,
  Loading,
  api,
  type User,
} from "./core";
import {
  Auth,
  authLink,
  Dashboard,
  SettingsPage,
  Create,
  Admin,
  Profile,
} from "./Account";
import Repository from "./Repository";

const themes = ["system", "light", "dark"];
function apply() {
  document.documentElement.dataset.theme =
    localStorage.theme === "dark" ||
    ((!localStorage.theme || localStorage.theme === "system") &&
      matchMedia("(prefers-color-scheme:dark)").matches)
      ? "dark"
      : "light";
  document.documentElement.lang = localStorage.language || "en";
}
apply();
matchMedia("(prefers-color-scheme:dark)").addEventListener("change", apply);
function Header() {
  const user = useContext(Account),
    [mobile, menu] = useState(false);
  const [theme, set] = useState(localStorage.theme || "system");
  const next = themes[(themes.indexOf(theme) + 1) % 3];
  const links = user
    ? [
        ["/dashboard", "Repositories"],
        ["/explore", "Explore"],
        ["/docs", "Documentation"],
        ...(user.admin ? [["/admin", "Admin"]] : []),
      ]
    : [
        ["/", "Overview"],
        ["/#features", "Features"],
        ["/explore", "Explore"],
        ["/docs", "Documentation"],
      ];
  const { hash } = useLocation();
  return (
    <header>
      <div className="wrap row">
        <Link to="/" className="brand">
          <img src={logo} alt="" />
          Peng<span>Git</span>
        </Link>
        <span className="by">by PikaStudio</span>
        <nav className={mobile ? "show" : ""}>
          {links.map(([to, label]) => (
            <NavLink
              key={to}
              to={to}
              className={({ isActive }) =>
                isActive && hash === new URL(to, location.origin).hash
                  ? "active"
                  : ""
              }
            >
              {t(label)}
            </NavLink>
          ))}
          {!user && (
            <Link className="compact" to={authLink("/login")}>
              {t("Sign in")}
            </Link>
          )}
        </nav>
        <button
          aria-label={t(next)}
          title={t(next)}
          className="plain"
          onClick={() => {
            localStorage.theme = next;
            set(next);
            apply();
            if (user)
              api("/profile", {
                bio: user.bio,
                prefs: JSON.stringify({
                  ...JSON.parse(user.prefs || "{}"),
                  theme: next,
                }),
              })
                .then(() => location.reload())
                .catch((e) => alert(e.message));
          }}
        >
          {theme === "system" ? (
            <Monitor />
          ) : theme === "light" ? (
            <Sun />
          ) : (
            <Moon />
          )}
        </button>
        {user ? (
          <>
            <Link aria-label={t("Notifications")} to="/dashboard#inbox">
              <Bell />
            </Link>
            <Link aria-label={t("Settings")} to="/settings">
              <img
                width="34"
                src={JSON.parse(user.prefs || "{}").avatar || avatar}
                alt=""
              />
            </Link>
          </>
        ) : (
          <>
            <Link className="wide" to={authLink("/login")}>
              {t("Sign in")}
            </Link>
            <Link className="btn primary" to={authLink("/register")}>
              {t("Get started")}
            </Link>
          </>
        )}
        <button
          className="plain compact"
          aria-label={t("Menu")}
          onClick={() => menu(!mobile)}
        >
          {mobile ? <X /> : <Menu />}
        </button>
      </div>
    </header>
  );
}
function Features() {
  return (
    <div id="features">
      <div className="wrap features">
        {[
          [GitBranch, "Real Git", "Push, pull, and clone over HTTPS."],
          [LockKeyhole, "Public & private", "Choose who can see your code."],
          [Users, "Built for teams", "Work together with issues and reviews."],
          [
            ShieldCheck,
            "Privacy first",
            "No ads, tracking, or selling your data.",
          ],
        ].map(([Icon, title, copy]) => (
          <div key={String(title)}>
            <div className="sprite">
              <Icon />
            </div>
            <div>
              <h3>{t(String(title))}</h3>
              <p>{t(String(copy))}</p>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
function Demo() {
  const [tab, set] = useState(0),
    [file, open] = useState("");
  const files: Record<string, string[]> = {
    src: ["index.ts", "main.ts"],
    assets: ["mountains.svg"],
    ".gitignore": ["dist/", "node_modules/"],
    "package.json": ['{ "name": "pengbrowser" }'],
    "README.md": ["PengBrowser — A different way to browse."],
  };
  return (
    <section className="wrap section">
      <div className="row justify-between">
        <h2>{t("Repository preview")}</h2>
        <span className="badge">{t("Interactive demo")}</span>
      </div>
      <div className="panel demo">
        <div className="pad">
          <h3 className="row">
            <img src={avatar} width="30" alt="" />
            <span className="blue">PikaStudio</span> / PengBrowser{" "}
            <span className="badge">
              <LockKeyhole size={13} /> {t("Private")}
            </span>
          </h3>
        </div>
        <div className="tabs">
          {[Code, CircleDot, GitPullRequest].map((Icon, i) => (
            <button
              key={i}
              className={tab === i ? "active" : ""}
              onClick={() => {
                set(i);
                open("");
              }}
            >
              <Icon />
              {t(["Code", "Issues", "Pull requests"][i])}
            </button>
          ))}
        </div>
        {tab ? (
          <div className="pad row">
            {tab === 1 ? <CircleDot /> : <GitPullRequest />}
            {t(
              tab === 1
                ? "Improve keyboard navigation"
                : "Update the welcome screen",
            )}
          </div>
        ) : (
          <div className="pad split">
            <div>
              <div className="row mb-4">
                <GitBranch />
                main{file && <button onClick={() => open("")}>← {file}</button>}
              </div>
              <div className="panel">
                {file ? (
                  <pre className="pad">{files[file].join("\n")}</pre>
                ) : (
                  Object.keys(files).map((name, i) => (
                    <button
                      className="line"
                      key={name}
                      onClick={() => open(name)}
                    >
                      {i < 2 ? (
                        <Folder className="blue" fill="currentColor" />
                      ) : (
                        <FileText />
                      )}
                      {name}
                    </button>
                  ))
                )}
              </div>
            </div>
            <div>
              <h3>{t("About")}</h3>
              <p>PengBrowser — A different way to browse.</p>
              <p className="row">
                <BookMarked />
                README
              </p>
              <p className="row">
                <GitFork />
                main
              </p>
            </div>
          </div>
        )}
      </div>
    </section>
  );
}
function Docs() {
  return (
    <main className="wrap section prose">
      <h2>{t("Getting started")}</h2>
      <p>
        {t(
          "Create an empty repository, then run these commands in a local project with a commit. Replace the example path with your repository path.",
        )}
      </p>
      <Terminal
        text={
          "git branch -M main\ngit remote add origin " +
          location.origin +
          "/zeke/example.git\ngit push -u origin main"
        }
      />
      <h2>{t("Frequently asked questions")}</h2>
      {[
        [
          "How do I authenticate?",
          "Create a personal access token in Settings. Use your username and enter the token when Git requests a password. Opening a browser requires a configured credential helper.",
        ],
        [
          "Can I edit files here?",
          "Clone the repository and make changes locally. Push your commits over HTTPS. Branches, tags and merges also use Git.",
        ],
        [
          "Who can read my code?",
          "Anyone can clone a public repository. Private repositories require permission. Git commits may include your email address.",
        ],
      ].map(([q, a]) => (
        <details key={q}>
          <summary>{t(q)}</summary>
          <p>{t(a)}</p>
        </details>
      ))}
    </main>
  );
}
function Landing() {
  const user = useContext(Account);
  return (
    <>
      <div className="hero">
        <div className="wrap">
          <h1>
            {t("Meet")} <span>PengGit.</span>
          </h1>
          <h2>{t("A different way to host your code.")}</h2>
          <p>
            {t(
              "Host your repositories, collaborate with your team, and keep control of your code.",
            )}
          </p>
          <div className="row">
            <Link
              className="btn primary"
              to={user ? "/dashboard" : "/register"}
            >
              {t(user ? "Dashboard" : "Get started for free")}
              <ArrowRight />
            </Link>
            <Link className="btn" to="/explore">
              <Compass />
              {t("Explore repositories")}
            </Link>
          </div>
        </div>
      </div>
      <Features />
      <Demo />
      <Docs />
    </>
  );
}
function App() {
  const { val, error } = useData<User>("/me"),
    loc = useLocation();
  if (val) {
    try {
      const prefs = JSON.parse(val.prefs || "{}");
      for (const key of ["theme", "language", "zone"])
        if (prefs[key]) localStorage[key] = prefs[key];
      apply();
    } catch {}
  }
  useEffect(() => {
    if (loc.hash) document.getElementById(loc.hash.slice(1))?.scrollIntoView();
    else window.scrollTo(0, 0);
  }, [loc, val, error]);
  if (!val && !error) return <Loading />;
  const protect = (page: React.ReactNode) =>
    val ? page : <Loading error={401} />;
  return (
    <Account.Provider value={val || null}>
      <div key={loc.key} className="site">
        <Header />
        <div className="grow">
          <Routes>
            <Route path="/" element={<Landing />} />
            {[400, 401, 403, 404, 413, 429, 500, 503].map((code) => (
              <Route
                key={code}
                path={"/error/" + code}
                element={<Loading error={code} />}
              />
            ))}
            <Route path="/docs" element={<Docs />} />
            {["login", "register", "forgot", "reset", "verify"].map((a) => (
              <Route key={a} path={"/" + a} element={<Auth action={a} />} />
            ))}
            <Route path="/dashboard" element={protect(<Dashboard />)} />
            <Route path="/explore" element={<Dashboard explore />} />
            <Route path="/settings" element={protect(<SettingsPage />)} />
            <Route path="/new" element={protect(<Create />)} />
            <Route path="/admin" element={protect(<Admin />)} />
            <Route path="/:owner" element={<Profile />} />
            <Route path="/:owner/:name/*" element={<Repository />} />
            <Route path="*" element={<Loading error={404} />} />
          </Routes>
        </div>
        <footer>
          <div className="wrap row">
            <img width="32" src={logo} alt="" /> PengGit by PikaStudio{" "}
            <Link className="ml-auto" to="/docs">
              {t("Documentation")}
            </Link>
            <button
              className="plain"
              onClick={() => {
                localStorage.language =
                  localStorage.language === "zh-TW" ? "en" : "zh-TW";
                if (val)
                  api("/profile", {
                    bio: val.bio,
                    prefs: JSON.stringify({
                      ...JSON.parse(val.prefs || "{}"),
                      language: localStorage.language,
                    }),
                  })
                    .then(() => location.reload())
                    .catch((e) => alert(e.message));
                else location.reload();
              }}
            >
              <Globe2 />
              {localStorage.language === "zh-TW" ? "English" : "繁體中文"}
            </button>
            {val && (
              <Link to="/settings">
                <Settings />
              </Link>
            )}
          </div>
        </footer>
      </div>
    </Account.Provider>
  );
}
createRoot(document.getElementById("root")!).render(
  <BrowserRouter>
    <App />
  </BrowserRouter>,
);
