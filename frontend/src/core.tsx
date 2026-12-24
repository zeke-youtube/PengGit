import { useState, useEffect, type ReactNode, createContext } from "react";
import { Link } from "react-router-dom";
import { Copy, Check } from "lucide-react";
import zh from "./zh-TW.json";
export type Repo = {
  disabled: boolean;
  owner: string;
  name: string;
  private: boolean;
  branch: string;
  id: string;
  role: string;
  description: string;
  starred: boolean;
  stars: number;
  size: number;
};
export type User = {
  name: string;
  email: string;
  bio: string;
  admin: boolean;
  verified: boolean;
  prefs: string;
  totp: boolean;
};
export const Account = createContext<User | null>(null);
export const t = (s: string) =>
  localStorage.language === "zh-TW"
    ? (zh as Record<string, string>)[s] || s
    : s;
export const date = (s: string | number) =>
  s
    ? new Date(typeof s === "string" ? s : s * 1000).toLocaleString(
        localStorage.language || "en",
        {
          timeZone: localStorage.zone || undefined,
          dateStyle: "medium",
          timeStyle: "short",
        },
      )
    : "—";
export const size = (s: number) =>
  s < 1024
    ? s + " B"
    : s < 1048576
      ? (s / 1024).toFixed(1) + " KiB"
      : s < 1073741824
        ? (s / 1048576).toFixed(1) + " MiB"
        : (s / 1073741824).toFixed(1) + " GiB";
export const enc = encodeURIComponent;
export const logo = "/assets/branding/logo.png";
export const avatar = "/assets/branding/avatar-default.png";
export function go(path: string) {
  location.assign(path);
}
export async function api(path: string, data?: unknown) {
  const res = await fetch(
    "/api" + path,
    data
      ? {
          method: "POST",
          headers: { "X-PengGit": "1", "Content-Type": "application/json" },
          body: JSON.stringify(data),
        }
      : undefined,
  );
  const json = await res.json().catch(() => null);
  if (!res.ok)
    throw Object.assign(new Error(json?.error || res.statusText), {
      status: res.status,
    });
  return json;
}
export function useData<T>(path: string) {
  const [data, set] = useState<{ val?: T; error?: number }>({});
  useEffect(() => {
    let live = true;
    set({});
    if (path)
      api(path)
        .then(
          (val) =>
            live &&
            set({
              val: val ?? (path === "/me" ? undefined : []),
              error: !val && path === "/me" ? 401 : undefined,
            }),
        )
        .catch((e) => live && set({ error: e.status || 503 }));
    return () => {
      live = false;
    };
  }, [path]);
  return data;
}
const errors: Record<number, [string, string]> = {
  400: ["REQUEST_CONFUSED", "Check your request and try again."],
  401: ["NEEDS_LOGIN", "Sign in to continue."],
  403: ["ACCESS_DENIED", "You need permission to view this page."],
  404: ["LOST_IN_SNOW", "We couldn’t find this page."],
  413: ["TOO_MUCH_FISH", "Try sending a smaller request."],
  429: ["NEEDS_A_BREAK", "Please wait before trying again."],
  500: ["SERVER_FROZEN", "Something went wrong. Please try again."],
  503: ["MAINTENANCE", "The service is temporarily unavailable."],
};
export function Loading({ error }: { error?: number }) {
  if (!error)
    return <div className="skeleton" aria-label={t("Loading")} role="status" />;
  const [code, message] = errors[error] || errors[500];
  return (
    <main className="wrap center text-center">
      <img width="95" className="mx-auto" src={logo} alt="PengGit" />
      <h1>{error}</h1>
      <code>PENGUIN_{code}</code>
      <p>{t(message)}</p>
      <div className="row justify-center">
        <Link
          className="btn primary"
          to={
            error === 401
              ? "/login?next=" + enc(location.pathname + location.search)
              : "/"
          }
        >
          {t(error === 401 ? "Sign in" : "Return home")}
        </Link>
        {error === 401 && (
          <Link className="btn" to="/">
            {t("Return home")}
          </Link>
        )}
        <button onClick={() => location.reload()}>{t("Retry")}</button>
      </div>
    </main>
  );
}
export function CopyText({ text }: { text: string }) {
  const [done, set] = useState(false);
  return (
    <button
      type="button"
      aria-label={t("Copy")}
      onClick={() =>
        navigator.clipboard
          .writeText(text)
          .then(() => {
            set(true);
            setTimeout(() => set(false), 1800);
          })
          .catch(() => prompt(t("Copy"), text))
      }
    >
      {done ? <Check /> : <Copy />}
    </button>
  );
}
export function Field({
  name,
  label,
  ...rest
}: {
  name: string;
  label: string;
} & React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <label>
      {t(label)}
      <input name={name} {...rest} />
    </label>
  );
}
export function Form({
  children,
  title,
  onSave,
  danger = false,
}: {
  children?: ReactNode;
  title: string;
  onSave: (f: Record<string, string>) => Promise<unknown>;
  danger?: boolean;
}) {
  const [busy, set] = useState(false),
    [error, err] = useState("");
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        if (busy) return;
        set(true);
        err("");
        try {
          await onSave(
            Object.fromEntries(new FormData(e.currentTarget)) as Record<
              string,
              string
            >,
          );
        } catch (e) {
          err((e as Error).message);
        } finally {
          set(false);
        }
      }}
    >
      {children}
      {error && (
        <div className="danger" role="alert">
          {error}
        </div>
      )}
      <button className={danger ? "danger" : "primary"} disabled={busy}>
        {busy ? "…" : t(title)}
      </button>
    </form>
  );
}
export const post = (p: string, data: unknown = {}, next = location.href) =>
  api(p, data).then(() => go(next));
export function Action({
  path,
  data = {},
  children,
  confirmText,
}: {
  path: string;
  data?: unknown;
  children: ReactNode;
  confirmText?: string;
}) {
  return (
    <button
      onClick={() => {
        if (!confirmText || confirm(confirmText))
          post(path, data).catch((e) => alert(e.message));
      }}
    >
      {children}
    </button>
  );
}
export function Terminal({ text }: { text: string }) {
  return (
    <div className="terminal">
      <CopyText text={text} />
      <pre>{text}</pre>
    </div>
  );
}
