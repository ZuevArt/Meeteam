import {
  useEffect,
  useState,
  useId,
  useRef,
  type FormEvent,
  type ReactNode,
} from "react";
import {
  restoreCatalog,
  rememberCatalogForm,
  resetCatalog,
} from "./catalogState";
import "./prototype.css";
import "./ui-refinement.css";
import "./catalog-design.css";

type Row = Record<string, any>;
let csrf = "";
async function api(path: string, data?: unknown, method?: string) {
  const response = await fetch(`/api${path}`, {
    method: method ?? (data === undefined ? "GET" : "POST"),
    headers: {
      ...(data === undefined ? {} : { "Content-Type": "application/json" }),
      "X-CSRF-Token": csrf,
    },
    body: data === undefined ? undefined : JSON.stringify(data),
  });
  const payload = await response.json();
  if (!response.ok)
    throw new Error(payload.message ?? `Ошибка ${response.status}`);
  return payload;
}
const labels: Record<string, string> = {
  pending: "На рассмотрении",
  offered: "Ждёт вашего подтверждения",
  accepted: "Вы в составе",
  rejected: "Отклонена",
  withdrawn: "Отозвана",
  expired: "Срок подтверждения истёк",
  closed: "Закрыта",
  recruiting: "Идёт набор",
  finalized: "Состав подтверждён",
  cancelled: "Команда расформирована",
  team_cancelled: "Команда расформирована",
  event_ended: "Мероприятие завершилось",
  active: "Опубликована",
  queued: "В очереди",
  running: "Импортируется",
  completed: "Завершён",
  partial: "Частичный результат",
  failed: "Ошибка",
  success: "Успешно",
  published: "Опубликовано",
  archived: "В архиве",
  hidden: "Скрыто",
};
const date = (v?: string) =>
  v && !v.startsWith("0001-")
    ? new Date(v).toLocaleString("ru-RU", {
        timeZone: "Europe/Moscow",
        day: "numeric",
        month: "short",
        year: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      }) + " (UTC+3)"
    : "Уточняется";
function eventDate(e: Row) {
  return e.start_precision === "month" && e.start_at
    ? new Date(e.start_at).toLocaleDateString("ru-RU", {
        month: "long",
        year: "numeric",
        timeZone: "Europe/Moscow",
      })
    : e.start_precision === "date" && e.start_at
      ? new Date(e.start_at).toLocaleDateString("ru-RU", {
          timeZone: "Europe/Moscow",
        })
      : date(e.start_at);
}
const status = (s: string) => (
  <span className={`badge ${s}`}>{labels[s] ?? s}</span>
);
function Field({
  name,
  label,
  type = "text",
  value,
  required = true,
  error,
  onChange,
  onBlur,
  min,
  max,
}: {
  name: string;
  label: string;
  min?: string;
  max?: string;
  onBlur?: (value: string) => void;
  error?: string;
  onChange?: () => void;
  type?: string;
  value?: string;
  required?: boolean;
}) {
  return (
    <label>
      {label}
      <input
        name={name}
        type={type}
        defaultValue={value}
        min={min}
        max={max}
        required={required}
        aria-invalid={Boolean(error)}
        aria-describedby={error ? `${name}-error` : undefined}
        onChange={onChange}
        onBlur={(e) => onBlur?.(e.currentTarget.value)}
      />
      {error && (
        <small className="field-error" role="alert" id={`${name}-error`}>
          {error}
        </small>
      )}
    </label>
  );
}
function Area({
  name,
  label,
  value,
  required = true,
}: {
  name: string;
  label: string;
  value?: string;
  required?: boolean;
}) {
  return (
    <label>
      {label}
      <textarea name={name} defaultValue={value} required={required} rows={3} />
    </label>
  );
}
function Select({
  name,
  label,
  options,
  value,
  multiple = false,
}: {
  name: string;
  label: string;
  options: string[];
  value?: string | string[];
  multiple?: boolean;
}) {
  const id = useId();
  if (multiple)
    return (
      <SkillPicker
        name={name}
        label={label}
        options={options}
        value={Array.isArray(value) ? value : []}
      />
    );
  return (
    <label htmlFor={id}>
      {label}
      <select
        id={id}
        name={name}
        defaultValue={value}
        required={!options.includes("")}
      >
        {!value && <option value="">Выберите</option>}
        {options.map((v) => (
          <option key={v}>{v}</option>
        ))}
      </select>
    </label>
  );
}
function SkillPicker({
  name,
  label,
  options,
  value = [],
  onChange,
  single = false,
  showHint = true,
  placeholder = "Найдите вариант по названию",
}: {
  name: string;
  label: string;
  options: string[];
  single?: boolean;
  showHint?: boolean;
  placeholder?: string;
  value?: string[];
  onChange?: (v: string[]) => void;
}) {
  const [selected, setSelected] = useState<string[]>(value);
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);
  const id = useId();
  const searchRef = useRef<HTMLInputElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const available = options.filter(
    (v) =>
      !selected.some((s) => s.toLocaleLowerCase() === v.toLocaleLowerCase()) &&
      v.toLocaleLowerCase().includes(query.toLocaleLowerCase()),
  );
  return (
    <fieldset
      className="skill-picker"
      onKeyDown={(e) => {
        if (e.key === "Escape" && open) {
          e.preventDefault();
          setOpen(false);
          triggerRef.current?.focus();
        }
      }}
    >
      <legend>{label}</legend>
      <div className="selected-skills">
        {selected.map((v) => (
          <span className="skill-chip" key={v}>
            <input type="hidden" name={name} value={v} />
            {v}
            <button
              type="button"
              aria-label={`Удалить ${v}`}
              onClick={() => {
                const next = selected.filter((s) => s !== v);
                setSelected(next);
                onChange?.(next);
                triggerRef.current?.focus();
              }}
            >
              ×
            </button>
          </span>
        ))}
      </div>
      <button
        ref={triggerRef}
        className="secondary add-skill"
        type="button"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen(!open)}
      >
        {open ? "Закрыть выбор" : "+ Добавить"}
      </button>
      {open && (
        <div className="skill-options" id={id}>
          <label>
            Поиск по списку
            <input
              ref={searchRef}
              type="search"
              autoFocus
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={placeholder}
              onKeyDown={(e) => {
                if (e.key === "Enter") e.preventDefault();
              }}
            />
          </label>
          <div className="skill-results" aria-label={label}>
            {available.map((v) => (
              <button
                type="button"
                className="skill-option"
                key={v}
                onClick={() => {
                  const next = single ? [v] : [...selected, v];
                  setSelected(next);
                  onChange?.(next);
                  setQuery("");
                  if (single) {
                    setOpen(false);
                    triggerRef.current?.focus();
                  } else searchRef.current?.focus();
                }}
              >
                {v}
                <span aria-hidden="true">+</span>
              </button>
            ))}
          </div>
          {available.length === 0 && (
            <p role="status">Ничего не найдено. Попробуйте другое название.</p>
          )}
        </div>
      )}
      {showHint && selected.length === 0 && (
        <small>
          {single
            ? "Выберите один вариант из списка"
            : "Выберите один или несколько вариантов из списка"}
        </small>
      )}
    </fieldset>
  );
}
function safeNext(fallback = "/me/profile") {
  const next = new URLSearchParams(location.search).get("next");
  if (!next) return fallback;
  try {
    const url = new URL(next, location.origin);
    return next.startsWith("/") && url.origin === location.origin
      ? url.pathname + url.search + url.hash
      : fallback;
  } catch {
    return fallback;
  }
}
function PendingCount({ count }: { count: number }) {
  return count > 0 ? (
    <span className="pending-count" aria-label={`Ожидают решения: ${count}`}>
      {count}
    </span>
  ) : null;
}
function TeamNav() {
  const { value } = useLoad("/me/teams", true);
  return (
    <a
      href="/me/teams"
      className={location.pathname === "/me/teams" ? "nav-active" : ""}
      aria-current={location.pathname === "/me/teams" ? "page" : undefined}
    >
      Мои команды{" "}
      <PendingCount
        count={
          value?.reduce((n: number, t: Row) => n + (t.pending_count ?? 0), 0) ??
          0
        }
      />
    </a>
  );
}
function ApplicationNav() {
  const { value } = useLoad("/me/applications", true);
  return (
    <a
      href="/me/applications"
      className={location.pathname === "/me/applications" ? "nav-active" : ""}
      aria-current={
        location.pathname === "/me/applications" ? "page" : undefined
      }
    >
      Заявки{" "}
      <PendingCount
        count={value?.filter((a: Row) => a.status === "offered").length ?? 0}
      />
    </a>
  );
}
function Countdown({ until }: { until: string }) {
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [until]);
  const seconds = Math.max(
    0,
    Math.floor((new Date(until).getTime() - now) / 1000),
  );
  return (
    <span
      className={`countdown ${seconds === 0 ? "elapsed" : ""}`}
      data-testid="reservation-countdown"
    >
      {seconds === 0
        ? "Приглашение истекло"
        : `Осталось ${Math.floor(seconds / 3600)} ч ${Math.floor(seconds / 60) % 60} мин ${seconds % 60} сек`}
    </span>
  );
}
function Toast({ message, close }: { message: string; close: () => void }) {
  const closeRef = useRef(close);
  closeRef.current = close;
  useEffect(() => {
    const timer = setTimeout(() => closeRef.current(), 3500);
    return () => clearTimeout(timer);
  }, [message]);
  return (
    <div className="toast" role="status">
      <span aria-hidden="true">✓</span>
      <span>{message}</span>
      <button type="button" aria-label="Закрыть уведомление" onClick={close}>
        ×
      </button>
    </div>
  );
}
function Form({
  children,
  submit,
  title,
  button = "Сохранить",
  className = "",
  actions,
}: {
  children?: ReactNode;
  submit: (f: FormData) => Promise<unknown>;
  title?: string;
  button?: string;
  className?: string;
  actions?: ReactNode;
}) {
  const [error, setError] = useState("");
  const [success, setSuccess] = useState(false);
  const [busy, setBusy] = useState(false);
  async function handle(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    setBusy(true);
    setError("");
    setSuccess(false);
    try {
      const result = await submit(f);
      setSuccess(result !== false);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка");
    } finally {
      setBusy(false);
    }
  }
  return (
    <form className={`form-panel ${className}`} onSubmit={handle}>
      {title && <h2>{title}</h2>}
      {children}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {success && <Toast message="Готово" close={() => setSuccess(false)} />}
      <div className="form-actions">
        <button disabled={busy}>{busy ? "Сохраняем…" : button}</button>
        {actions}
      </div>
    </form>
  );
}
const text = (f: FormData, k: string) => String(f.get(k) ?? "");
const data = (f: FormData) => Object.fromEntries(f.entries());
function Button({
  children,
  run,
  danger = false,
  confirmMessage,
}: {
  children: ReactNode;
  run: () => Promise<unknown>;
  danger?: boolean;
  confirmMessage?: string;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [confirming, setConfirming] = useState(false);
  async function execute() {
    setBusy(true);
    try {
      await run();
      setError("");
      setConfirming(false);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <span className="action">
      {confirming ? (
        <span
          className="confirm-action"
          role="alertdialog"
          aria-label="Подтверждение действия"
        >
          <span>{confirmMessage}</span>
          <span className="inline">
            <button type="button" disabled={busy} onClick={execute}>
              {busy ? "Выполняем…" : "Подтвердить"}
            </button>
            <button
              type="button"
              className="secondary"
              disabled={busy}
              onClick={() => setConfirming(false)}
            >
              Отмена
            </button>
          </span>
        </span>
      ) : (
        <button
          type="button"
          className={danger ? "danger" : "secondary"}
          disabled={busy}
          onClick={() => (confirmMessage ? setConfirming(true) : execute())}
        >
          {busy ? "Выполняем…" : children}
        </button>
      )}
      {error && (
        <small className="error" role="alert">
          {error}
        </small>
      )}
    </span>
  );
}

export default function Prototype() {
  const [user, setUser] = useState<Row | null>(null);
  const [ready, setReady] = useState(false);
  const [dict, setDict] = useState<Row>({ roles: [], skills: [] });
  const path = location.pathname;
  useEffect(() => {
    Promise.all([api("/auth/me"), api("/dictionaries")])
      .then(([m, d]) => {
        setUser(m.user);
        csrf = m.user?.csrf ?? "";
        setDict(d);
      })
      .catch(() => {})
      .finally(() => setReady(true));
  }, []);
  return (
    <div className="prototype">
      <a className="skip-link" href="#main-content">
        К содержимому
      </a>
      <header className="site-header">
        {path === "/" ? (
          <span className="logo">
            mee<span>team</span>
            <i>●</i>
          </span>
        ) : (
          <a className="logo" href="/">
            mee<span>team</span>
            <i>●</i>
          </a>
        )}
        <nav aria-label="Основная навигация">
          <a
            href="/"
            className={
              path === "/" || path.startsWith("/events/") ? "nav-active" : ""
            }
            aria-current={path === "/" ? "page" : undefined}
          >
            Хакатоны
          </a>
          {user && (
            <>
              <TeamNav />
              <ApplicationNav />
              <a
                href="/me/profile"
                className={
                  path === "/me/profile" || path.startsWith("/profiles/")
                    ? "nav-active"
                    : ""
                }
                aria-current={path === "/me/profile" ? "page" : undefined}
              >
                Профиль
              </a>
            </>
          )}
          {user?.role === "admin" && (
            <a
              href="/admin"
              className={path.startsWith("/admin") ? "nav-active" : ""}
            >
              Администратор
            </a>
          )}
          {user ? (
            <Button
              run={async () => {
                await api("/auth/logout", {});
                location.href = "/";
              }}
            >
              Выйти
            </Button>
          ) : (
            <a className="nav-login" href="/login">
              Войти
            </a>
          )}
        </nav>
      </header>
      <main id="main-content">
        {!ready ? (
          <p>Загружаем…</p>
        ) : (
          <>
            {path === "/" ? (
              <Catalog user={user} />
            ) : path === "/login" || path === "/register" ? (
              <Auth path={path} dict={dict} />
            ) : path.startsWith("/admin") ? (
              <Gate user={user} admin>
                <Admin />
              </Gate>
            ) : path === "/me/profile" ? (
              <Gate user={user}>
                <Profile dict={dict} />
              </Gate>
            ) : path === "/me/teams" ? (
              <Gate user={user}>
                <MyTeams />
              </Gate>
            ) : path === "/me/applications" ? (
              <Gate user={user}>
                <Applications />
              </Gate>
            ) : path === "/teams/new" ? (
              <Gate user={user} create>
                <NewTeam dict={dict} />
              </Gate>
            ) : path.startsWith("/events/") ? (
              <EventPage
                id={decodeURIComponent(path.split("/")[2])}
                user={user}
              />
            ) : path.startsWith("/teams/") ? (
              <TeamPage
                id={decodeURIComponent(path.split("/")[2])}
                user={user}
                dict={dict}
              />
            ) : path.startsWith("/profiles/") ? (
              <PublicProfile id={path.split("/")[2]} />
            ) : (
              <h1>Страница не найдена</h1>
            )}
          </>
        )}
      </main>
      <footer>
        <a className="footer-brand" href="/">
          meeteam
        </a>
        <small>
          Участие в команде не заменяет регистрацию у организатора хакатона.
        </small>
      </footer>
    </div>
  );
}
function Gate({
  user,
  admin,
  create,
  children,
}: {
  user: Row | null;
  admin?: boolean;
  create?: boolean;
  children: ReactNode;
}) {
  useEffect(() => {
    if (create && !user)
      location.replace(
        `/register?next=${encodeURIComponent(location.pathname + location.search)}`,
      );
  }, [create, user]);
  return !user ? (
    <section className="auth-gate">
      <span className="eyebrow">ВАША КОМАНДА НАЧИНАЕТСЯ ЗДЕСЬ</span>
      <h1>{create ? "Станьте капитаном" : "Продолжим знакомство"}</h1>
      <p>Создайте аккаунт, чтобы собирать команду и откликаться на вакансии.</p>
      <a
        className="primary-link"
        href={`/register?next=${encodeURIComponent(location.pathname + location.search)}`}
      >
        Зарегистрироваться
      </a>
      <p>
        Уже с нами?{" "}
        <a
          href={`/login?next=${encodeURIComponent(location.pathname + location.search)}`}
        >
          Войти
        </a>
      </p>
    </section>
  ) : admin && user.role !== "admin" ? (
    <p>Доступ только для администратора.</p>
  ) : (
    <>{children}</>
  );
}
function useLoad(path: string, poll = false) {
  const [value, setValue] = useState<any>(null);
  const [error, setError] = useState("");
  const load = () =>
    path
      ? api(path)
          .then((v) => {
            setValue(v);
            setError("");
          })
          .catch((e) => setError(e.message))
      : Promise.resolve();
  useEffect(() => {
    void load();
    if (!poll) return;
    const timer = setInterval(() => {
      if (!document.hidden) void load();
    }, 5000);
    const focus = () => void load();
    window.addEventListener("focus", focus);
    return () => {
      clearInterval(timer);
      window.removeEventListener("focus", focus);
    };
  }, [path, poll]);
  return { value, error, load };
}
function ErrorLine({ error }: { error: string }) {
  return error ? (
    <p className="error" role="alert">
      {error}
    </p>
  ) : null;
}
function createTeamHref(user: Row | null, event?: string) {
  const next = `/teams/new${event ? `?event=${encodeURIComponent(event)}` : ""}`;
  return user ? next : `/register?next=${encodeURIComponent(next)}`;
}
function UiIcon({
  name,
}: {
  name: "search" | "filters" | "calendar" | "people";
}) {
  return (
    <svg
      className="ui-icon"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {name === "search" ? (
        <>
          <circle cx="10.5" cy="10.5" r="6.5" />
          <path d="m16 16 4 4" />
        </>
      ) : name === "filters" ? (
        <>
          <path d="M4 7h16M4 17h16" />
          <circle cx="9" cy="7" r="2" fill="var(--surface)" />
          <circle cx="15" cy="17" r="2" fill="var(--surface)" />
        </>
      ) : name === "calendar" ? (
        <>
          <rect x="4" y="5" width="16" height="16" rx="3" />
          <path d="M8 3v4m8-4v4M4 11h16" />
        </>
      ) : (
        <>
          <circle cx="9" cy="8" r="3" />
          <path d="M3 21v-3a6 6 0 0 1 12 0v3M16 5a3 3 0 0 1 0 6m5 10v-3a6 6 0 0 0-3-5.2" />
        </>
      )}
    </svg>
  );
}
function EventMark({ variant = 0 }: { variant?: number }) {
  return (
    <svg
      className={`event-mark event-mark-${variant % 3}`}
      viewBox="0 0 160 160"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.2"
      aria-hidden="true"
    >
      {variant % 3 === 0 ? (
        <>
          <path d="M80 10 140 45v70l-60 35-60-35V45Z" />
          <path d="m20 45 60 35 60-35M80 80v70M80 10v70m-60 35 60-35 60 35" />
          <path d="m50 27 60 35v70M110 27 50 62v70M20 80l60 35 60-35" />
        </>
      ) : variant % 3 === 1 ? (
        <>
          {[0, 30, 60, 90, 120, 150].map((angle) => (
            <ellipse
              key={angle}
              cx="80"
              cy="80"
              rx="27"
              ry="69"
              transform={`rotate(${angle} 80 80)`}
            />
          ))}
          <circle cx="80" cy="80" r="9" fill="currentColor" />
        </>
      ) : (
        <>
          {[0, 1, 2, 3, 4].map((n) => (
            <rect
              key={n}
              x={19 + n * 10}
              y={19 + n * 10}
              width={122 - n * 20}
              height={122 - n * 20}
              rx="10"
              transform={`rotate(${n * 8} 80 80)`}
            />
          ))}
        </>
      )}
    </svg>
  );
}
function eventTheme(e: Row) {
  return (
    [...String(e.id ?? e.title)].reduce(
      (sum, ch) => sum + ch.charCodeAt(0),
      0,
    ) % 6
  );
}
function eventSource(e: Row) {
  const names: Record<string, string> = {
    "hackathons-rus": "Хакатоны.рус",
    "hackathons-pro": "Hackathons.pro",
    "hackathon-radar": "Hackathon Radar",
    codenrock: "Codenrock",
    devpost: "Devpost",
    devfolio: "Devfolio",
    kaggle: "Kaggle",
    hacklist: "HackList",
  };
  return e.source_name || names[String(e.id).split(":")[0]] || "";
}
function eventDuration(e: Row): number | null {
  const { start_at: start, end_at: end } = e;
  if (
    !start ||
    !end ||
    start.startsWith("0001-") ||
    end.startsWith("0001-") ||
    !Number.isFinite(Date.parse(start)) ||
    !Number.isFinite(Date.parse(end)) ||
    Date.parse(end) < Date.parse(start)
  )
    return null;
  return Math.max(
    1,
    e.start_precision === "date"
      ? (Date.parse(end.slice(0, 10)) - Date.parse(start.slice(0, 10))) /
          86400000 +
          1
      : Math.ceil((Date.parse(end) - Date.parse(start)) / 86400000),
  );
}
function displayTags(e: Row): string[] {
  const metadata = new Set([
    "online",
    "offline",
    "hybrid",
    "онлайн",
    "офлайн",
    "гибрид",
    "регистрация открыта",
  ]);
  return (e.tags ?? []).filter(
    (tag: string) => !metadata.has(tag.toLocaleLowerCase().trim()),
  );
}
function compactDate(value?: string, precision?: string) {
  if (!value || value.startsWith("0001-") || Number.isNaN(Date.parse(value)))
    return "Дата не указана";
  return new Date(value).toLocaleDateString("ru-RU", {
    timeZone: "Europe/Moscow",
    ...(precision === "month" ? {} : { day: "numeric" }),
    month: "short",
    year: "numeric",
  });
}
function CatalogCard({ event: e }: { event: Row }) {
  const theme = eventTheme(e);
  const format =
    (
      { online: "Онлайн", offline: "Офлайн", hybrid: "Гибрид" } as Record<
        string,
        string
      >
    )[e.format] || "Формат уточняется";
  return (
    <a
      className={`event-card catalog-card theme-${theme}`}
      href={`/events/${encodeURIComponent(e.id)}`}
    >
      <div className="event-cover">
        <div className="cover-meta">
          <span>{format}</span>
          <span>{eventSource(e)}</span>
        </div>
        <h3>{e.title}</h3>
        <EventMark variant={theme} />
      </div>
      <div className="event-card-content">
        <div className="tags">
          {displayTags(e)
            .slice(0, 2)
            .map((tag: string) => (
              <span key={tag}>{tag}</span>
            ))}
        </div>
        <p className="event-description">
          {e.summary || e.description || "Описание временно недоступно."}
        </p>
        <dl className="catalog-card-facts">
          <div className="event-period">
            <dt>
              <UiIcon name="calendar" />
              {e.end_at ? "Проведение" : "Начало хакатона"}
              {eventDuration(e) !== null && (
                <span className="duration-note">· {eventDuration(e)} дн.</span>
              )}
            </dt>
            <dd>
              {compactDate(e.start_at, e.start_precision)}
              {e.end_at &&
                e.start_at?.slice(0, 10) !== e.end_at.slice(0, 10) && (
                  <>
                    <span className="date-separator"> — </span>
                    {compactDate(e.end_at, e.start_precision)}
                  </>
                )}
            </dd>
          </div>
          <div>
            <dt>Регистрация до</dt>
            <dd>
              {e.registration_deadline_at
                ? date(e.registration_deadline_at)
                : "Срок не подтверждён"}
            </dd>
          </div>
          <div className="prize-fact">
            <dt>Призовой фонд</dt>
            <dd>
              {e.prize_status === "none"
                ? "Не предусмотрен"
                : e.prize_pool || "Не указан"}
            </dd>
          </div>
        </dl>
        <div className="catalog-card-bottom">
          <span
            className={
              e.open_team_count > 0
                ? "team-availability has-openings"
                : "team-availability"
            }
          >
            <UiIcon name="people" />
            {e.open_team_count > 0
              ? `Идёт набор · ${e.open_team_count}`
              : `Команд: ${e.team_count ?? 0}`}
          </span>
          <span className="card-open">Подробнее</span>
        </div>
      </div>
    </a>
  );
}
function Catalog({ user }: { user: Row | null }) {
  const [{ params, draft }] = useState(restoreCatalog);
  const [filtersOpen, setFiltersOpen] = useState(false);
  const requestedLimit = Number(params.get("limit") ?? 24);
  const pageSize =
    Number.isInteger(requestedLimit) &&
    requestedLimit >= 1 &&
    requestedLimit <= 100
      ? requestedLimit
      : 24;
  const requestedOffset = Number(params.get("offset") ?? 0);
  const offset = Number.isFinite(requestedOffset)
    ? Math.floor(Math.max(0, requestedOffset) / pageSize) * pageSize
    : 0;
  const query = new URLSearchParams(params);
  query.set("limit", String(pageSize));
  query.set("offset", String(offset));
  const { value, error } = useLoad(`/events?${query.toString()}`, true);
  const { value: facets } = useLoad("/event-filters");
  const totalPages = value ? Math.ceil(value.count / pageSize) : 0;
  const currentPage = Math.floor(offset / pageSize) + 1;
  const pageNumbers = [
    ...new Set([
      1,
      currentPage - 2,
      currentPage - 1,
      currentPage,
      currentPage + 1,
      currentPage + 2,
      totalPages,
    ]),
  ]
    .filter((n) => n >= 1 && n <= totalPages)
    .sort((a, b) => a - b);
  function page(n: number) {
    const p = new URLSearchParams(location.search);
    p.set("limit", String(pageSize));
    p.set("offset", String((n - 1) * pageSize));
    return `/?${p}#catalog`;
  }
  useEffect(() => {
    if (value?.count > 0 && offset >= value.count)
      location.replace(page(totalPages));
  }, [value?.count, offset, pageSize]);
  return (
    <>
      <section id="catalog" className="catalog-page">
        <div className="catalog-heading">
          <div className="catalog-title">
            <h1>Хакатоны</h1>
            <span className="result-total" aria-live="polite">
              {value?.count ?? "…"}
            </span>
          </div>
          <a className="primary-link" href={createTeamHref(user)}>
            Создать команду
          </a>
        </div>
        <form
          className="catalog-browser"
          action="/#catalog"
          onSubmit={(e) =>
            rememberCatalogForm(e.currentTarget, location.search, true)
          }
          onChange={(e) => {
            const form = e.currentTarget;
            requestAnimationFrame(() =>
              rememberCatalogForm(form, location.search),
            );
          }}
          onClick={(e) => {
            if ((e.target as HTMLElement).closest(".reset-link")) return;
            const form = e.currentTarget;
            requestAnimationFrame(() => {
              if (form.isConnected) rememberCatalogForm(form, location.search);
            });
          }}
        >
          <aside
            className={`catalog-filters${filtersOpen ? " is-open" : ""}`}
            aria-label="Фильтры хакатонов"
          >
            <div className="filter-heading">
              <h2>
                <UiIcon name="filters" />
                Фильтры
              </h2>
              <button
                type="button"
                className="secondary mobile-filter-toggle"
                aria-expanded={filtersOpen}
                aria-controls="filter-fields"
                onClick={() => setFiltersOpen(!filtersOpen)}
              >
                {filtersOpen ? "Скрыть" : "Показать"}
              </button>
            </div>
            <div className="filter-fields" id="filter-fields">
              <fieldset className="format-filter">
                <legend>Формат участия</legend>
                {[
                  ["online", "Онлайн"],
                  ["offline", "Офлайн"],
                  ["hybrid", "Гибрид"],
                ].map(([key, label]) => (
                  <label className="checkbox" key={key}>
                    <input
                      type="checkbox"
                      name="format"
                      value={key}
                      defaultChecked={draft
                        .getAll("format")
                        .some((v) => v === key || v === label)}
                    />
                    {label}
                  </label>
                ))}
              </fieldset>
              {facets && (
                <SkillPicker
                  name="tag"
                  label="Темы"
                  showHint={false}
                  options={facets.tags.map((t: Row) => t.tag)}
                  value={draft.getAll("tag")}
                />
              )}
              <label>
                Валюта призов
                <select
                  name="currency"
                  defaultValue={draft.get("currency") || ""}
                >
                  <option value="">Все валюты</option>
                  <option value="RUB">Рубли</option>
                  <option value="USD">Доллары США</option>
                  <option value="EUR">Евро</option>
                  <option value="INR">Индийские рупии</option>
                </select>
              </label>
              <label className="checkbox filter-check">
                <input
                  name="recruiting"
                  type="checkbox"
                  value="true"
                  defaultChecked={draft.get("recruiting") === "true"}
                />
                Есть свободные места в командах
              </label>
              <div className="filter-actions">
                <button>Применить фильтры</button>
                <a href="/" className="reset-link" onClick={resetCatalog}>
                  Сбросить
                </a>
              </div>
            </div>
          </aside>
          <div className="catalog-results">
            <div className="catalog-search">
              <label className="search-input">
                <span className="sr-only">Название или описание</span>
                <UiIcon name="search" />
                <input
                  name="q"
                  type="search"
                  placeholder="Название, тема или технология"
                  defaultValue={draft.get("q") ?? ""}
                />
              </label>
              <button>Найти</button>
            </div>
            <div className="catalog-toolbar">
              <label className="sort-control">
                <span>Сортировка</span>
                <select
                  name="sort"
                  defaultValue={draft.get("sort") || "registration_end"}
                  onChange={(e) => e.currentTarget.form?.requestSubmit()}
                >
                  <option value="registration_end">По сроку регистрации</option>
                  <option value="newest">Сначала новые</option>
                  <option value="prize">По призовому фонду</option>
                  <option value="teams">По числу команд</option>
                </select>
              </label>
              <label className="limit-control">
                <span>На странице</span>
                <select
                  name="limit"
                  defaultValue={Number(draft.get("limit")) || pageSize}
                  onChange={(e) => e.currentTarget.form?.requestSubmit()}
                >
                  {[...new Set([12, 24, 48, 96, pageSize])]
                    .sort((a, b) => a - b)
                    .map((size) => (
                      <option key={size} value={size}>
                        {size}
                      </option>
                    ))}
                </select>
              </label>
            </div>
            <ErrorLine error={error} />
            {!value && !error && <p>Загружаем события…</p>}
            <div className="cards catalog-cards">
              {value?.events.map((e: Row) => (
                <CatalogCard key={e.id} event={e} />
              ))}
            </div>
            {value?.events.length === 0 && (
              <div className="empty">
                Подходящих событий пока нет. Измените поиск или дождитесь нового
                импорта.
              </div>
            )}
            {value?.count > 0 && currentPage <= totalPages && (
              <div className="catalog-pagination-wrap">
                <nav
                  className="pagination catalog-pagination"
                  aria-label="Страницы хакатонов"
                >
                  {currentPage > 1 ? (
                    <a
                      className="page-direction"
                      href={page(currentPage - 1)}
                      aria-label="Предыдущая страница"
                    >
                      ← Назад
                    </a>
                  ) : (
                    <span
                      className="page-direction page-disabled"
                      aria-disabled="true"
                    >
                      ← Назад
                    </span>
                  )}
                  <div className="page-numbers">
                    {pageNumbers.map((n, index) => (
                      <span className="pagination-entry" key={n}>
                        {index > 0 && n - pageNumbers[index - 1] > 1 && (
                          <span className="page-gap" aria-hidden="true">
                            …
                          </span>
                        )}
                        {n === currentPage ? (
                          <span
                            className="page-number page-current"
                            aria-current="page"
                            aria-label={`Страница ${n}, текущая`}
                          >
                            {n}
                          </span>
                        ) : (
                          <a
                            className="page-number"
                            href={page(n)}
                            aria-label={`Страница ${n}`}
                          >
                            {n}
                          </a>
                        )}
                      </span>
                    ))}
                  </div>
                  {currentPage < totalPages ? (
                    <a
                      className="page-direction"
                      href={page(currentPage + 1)}
                      aria-label="Следующая страница"
                    >
                      Далее →
                    </a>
                  ) : (
                    <span
                      className="page-direction page-disabled"
                      aria-disabled="true"
                    >
                      Далее →
                    </span>
                  )}
                </nav>
                <p className="pagination-summary">
                  {offset + 1}–{Math.min(offset + pageSize, value.count)} из{" "}
                  {value.count} · Страница {currentPage} из {totalPages}
                </p>
              </div>
            )}
          </div>
        </form>
      </section>
    </>
  );
}
function EventFacts({
  event: e,
  showEventDates = true,
}: {
  event: Row;
  showEventDates?: boolean;
}) {
  const end = e.end_at;
  const validEnd =
    end && !end.startsWith("0001-") && !Number.isNaN(new Date(end).getTime());
  const duration = eventDuration(e);
  return (
    <dl className="card-facts event-facts">
      {showEventDates && (
        <>
          <div>
            <dt>Начало хакатона</dt>
            <dd>{eventDate(e)}</dd>
          </div>
          <div>
            <dt>Окончание хакатона</dt>
            <dd>
              {validEnd
                ? eventDate({ ...e, start_at: end })
                : "Дата не получена"}
            </dd>
          </div>
        </>
      )}
      {duration !== null && (
        <div>
          <dt>Длительность хакатона</dt>
          <dd>{duration} дн.</dd>
        </div>
      )}
      {e.registration_start_at && (
        <div>
          <dt>Начало регистрации</dt>
          <dd>{date(e.registration_start_at)}</dd>
        </div>
      )}
      <div>
        <dt>Окончание регистрации</dt>
        <dd>
          {e.registration_deadline_at
            ? date(e.registration_deadline_at)
            : "Срок не подтверждён"}
        </dd>
      </div>
      <div>
        <dt>Призовой фонд</dt>
        <dd>
          {e.prize_status === "none"
            ? "Не предусмотрен"
            : e.prize_pool || "Не указан"}
        </dd>
      </div>
    </dl>
  );
}
function passwordHint(value: string) {
  if (Array.from(value).length < 10)
    return "Пароль слишком короткий. Используйте не меньше 10 символов.";
  if (new TextEncoder().encode(value).length > 72)
    return "Пароль слишком длинный. Сократите его или используйте латинские буквы.";
  return "";
}
function Auth({ path, dict }: { path: string; dict: Row }) {
  const register = path === "/register";
  const [passwordError, setPasswordError] = useState("");
  const [repeatError, setRepeatError] = useState("");
  return (
    <Form
      className="auth-form"
      title={register ? "Начнём знакомство" : "С возвращением"}
      button={register ? "Создать аккаунт" : "Войти"}
      submit={async (f) => {
        const password = text(f, "password");
        setPasswordError("");
        setRepeatError("");
        if (register && passwordHint(password)) {
          setPasswordError(passwordHint(password));
          return false;
        }
        if (register && password !== text(f, "repeat")) {
          setRepeatError("Пароли различаются. Введите тот же пароль ещё раз.");
          return false;
        }
        if (register && !f.getAll("skills").length)
          throw new Error("Добавьте хотя бы один навык");
        await api(
          register ? "/auth/register" : "/auth/login",
          register
            ? {
                email: text(f, "email"),
                password: text(f, "password"),
                name: text(f, "name"),
                consent: f.has("consent"),
                skills: f.getAll("skills"),
              }
            : data(f),
        );
        location.href = safeNext();
      }}
    >
      {register && (
        <>
          <Field name="name" label="Как вас зовут?" />
          <Select
            name="skills"
            label="Ваши навыки"
            multiple
            options={dict.skills}
          />
        </>
      )}
      <Field name="email" label="Email" type="email" />
      {register && (
        <small>
          Email нужен для входа и хранится приватно. Подтверждение и отправка
          писем не требуются.
        </small>
      )}
      <Field
        name="password"
        label="Пароль"
        type="password"
        error={passwordError}
        onChange={() => setPasswordError("")}
        onBlur={(value) =>
          register && value && setPasswordError(passwordHint(value))
        }
      />
      {register && (
        <small>
          Не меньше 10 символов. Для длинного пароля используйте латинские
          буквы, цифры и знаки.
        </small>
      )}
      {register && (
        <>
          <Field
            name="repeat"
            label="Повтор пароля"
            type="password"
            error={repeatError}
            onChange={() => setRepeatError("")}
          />
          <label className="checkbox">
            <input name="consent" type="checkbox" required />Я согласен с
            правилами сервиса: достоверные сведения, уважительное общение.
            Профиль виден по ссылке, email приватен; контакт раскрывается
            капитану и участнику после вступления. Аккаунт и персональные данные
            можно удалить в профиле.
          </label>
        </>
      )}
      <p>
        <a href={`${register ? "/login" : "/register"}${location.search}`}>
          {register
            ? "Уже есть аккаунт? Войти"
            : "Нет аккаунта? Зарегистрироваться"}
        </a>
      </p>
    </Form>
  );
}
function ProfileAvatar({ p }: { p: Row }) {
  return p.has_avatar ? (
    <img
      className="avatar"
      src={`/api/profiles/${p.id}/avatar?v=${p.avatar_version ?? ""}`}
      alt={`Аватар ${p.name}`}
    />
  ) : (
    <span className="avatar avatar-placeholder" aria-hidden="true">
      {p.name?.slice(0, 1)}
    </span>
  );
}
function ChangePhoto({ uploaded }: { uploaded: () => Promise<unknown> }) {
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState(false);
  return (
    <div className="change-photo">
      <input
        ref={input}
        className="sr-only"
        type="file"
        accept="image/png,image/jpeg"
        aria-label="Выбрать фото профиля"
        tabIndex={-1}
        onChange={async (e) => {
          const file = e.currentTarget.files?.[0];
          e.currentTarget.value = "";
          if (!file) return;
          setError("");
          setSuccess(false);
          if (
            !["image/png", "image/jpeg"].includes(file.type) ||
            file.size > 512 * 1024
          ) {
            setError("Выберите PNG или JPEG размером до 512 КБ.");
            return;
          }
          setBusy(true);
          try {
            const response = await fetch("/api/me/avatar", {
              method: "POST",
              headers: { "X-CSRF-Token": csrf },
              body: file,
            });
            if (!response.ok) throw new Error((await response.json()).message);
            await uploaded();
            setSuccess(true);
          } catch (e) {
            setError(
              e instanceof Error
                ? e.message
                : "Не удалось загрузить фото. Попробуйте ещё раз.",
            );
          } finally {
            setBusy(false);
          }
        }}
      />
      <button
        type="button"
        className="secondary change-photo-button"
        disabled={busy}
        onClick={() => input.current?.click()}
      >
        {busy ? "Загружаем…" : "Изменить фото"}
      </button>
      {error && (
        <small className="field-error" role="alert">
          {error}
        </small>
      )}
      {success && (
        <Toast message="Фото обновлено" close={() => setSuccess(false)} />
      )}
    </div>
  );
}
function Profile({ dict }: { dict: Row }) {
  const { value: p, error, load } = useLoad("/me/profile");
  const [avatarVersion, setAvatarVersion] = useState(0);
  return (
    <>
      <h1>Ваш профиль</h1>
      <ErrorLine error={error} />
      {p && (
        <>
          <Form
            className="profile-form"
            submit={async (f) => {
              await api(
                "/me/profile",
                { ...data(f), skills: f.getAll("skills") },
                "PUT",
              );
              await load();
              if (new URLSearchParams(location.search).has("next"))
                location.href = safeNext();
            }}
          >
            <div className="profile-identity">
              <div className="profile-photo">
                <ProfileAvatar p={{ ...p, avatar_version: avatarVersion }} />
                <ChangePhoto
                  uploaded={async () => {
                    setAvatarVersion(Date.now());
                    await load();
                  }}
                />
              </div>
              <Field name="name" label="Имя" value={p.name} />
            </div>
            <Select
              name="skills"
              label="Навыки"
              options={dict.skills}
              value={p.skills}
              multiple
            />
            <div className="form-columns">
              <Select
                name="role"
                label="Желаемая роль"
                options={["", ...dict.roles]}
                value={p.role}
              />
              <Field
                name="contact"
                label="Контакт — виден после вступления в команду"
                required={false}
                value={p.contact}
              />
            </div>
            <div className="form-columns">
              <Area
                name="experience"
                label="Опыт"
                required={false}
                value={p.experience}
              />
              <Area
                name="description"
                label="О себе"
                required={false}
                value={p.description}
              />
            </div>
          </Form>
          <div className="profile-footer-grid">
            <div className="profile-preview">
              <h2>Так вас увидит команда</h2>
              <p>
                Имя, навыки, опыт и описание доступны в публичном профиле. Email
                остаётся приватным.
              </p>
              <a
                className="secondary-link"
                href={`/profiles/${p.id}?back=${encodeURIComponent("/me/profile")}`}
              >
                Посмотреть публичный профиль ↗
              </a>
            </div>
            <section
              className="account-settings"
              aria-label="Управление аккаунтом"
            >
              <Form
                title="Удалить аккаунт"
                button="Удалить аккаунт и мои данные"
                submit={async (f) => {
                  if (
                    !confirm(
                      "Удалить аккаунт, профиль, заявки и все сведения о вас? Это действие необратимо.",
                    )
                  )
                    throw new Error("Удаление отменено");
                  await api("/me/account", data(f), "DELETE");
                  location.href = "/";
                }}
              >
                <p>
                  Для подтверждения введите пароль. Капитанство перейдёт другому
                  участнику; пустая команда будет удалена.
                </p>
                <Field name="password" label="Текущий пароль" type="password" />
              </Form>
            </section>
          </div>
        </>
      )}
    </>
  );
}
function PublicProfile({ id }: { id: string }) {
  const { value: p, error } = useLoad(`/profiles/${id}`);
  let back = "/";
  const requestedBack = new URLSearchParams(location.search).get("back");
  try {
    const candidate = new URL(
      requestedBack || document.referrer || "/",
      location.origin,
    );
    if (
      candidate.origin === location.origin &&
      candidate.pathname !== location.pathname
    )
      back = candidate.pathname + candidate.search + candidate.hash;
  } catch {
    /* Keep the catalog fallback for malformed referrers. */
  }
  return (
    <>
      <ErrorLine error={error} />
      {p && (
        <article className="detail public-profile">
          <a className="profile-back secondary-link" href={back}>
            ← Назад
          </a>
          <div className="profile-identity">
            <ProfileAvatar p={{ ...p, id }} />
            <div>
              <span className="eyebrow">УЧАСТНИК MEETEAM</span>
              <h1>{p.name}</h1>
              {p.role && <p className="lead">{p.role}</p>}
            </div>
          </div>
          <div className="tags profile-skills">
            {p.skills?.map((skill: string) => (
              <span key={skill}>{skill}</span>
            ))}
          </div>
          <div className="profile-resume">
            <section>
              <h2>Опыт</h2>
              <p className="preserve">
                {p.experience || "Участник пока не добавил опыт."}
              </p>
            </section>
            <section>
              <h2>О себе</h2>
              <p className="preserve">
                {p.description || "Участник пока не рассказал о себе."}
              </p>
            </section>
          </div>
        </article>
      )}
    </>
  );
}
function EventPage({ id, user }: { id: string; user: Row | null }) {
  const { value: e, error } = useLoad(
    `/events/${encodeURIComponent(id)}`,
    true,
  );
  const { value: teams } = useLoad(
    `/events/${encodeURIComponent(id)}/teams`,
    true,
  );
  return (
    <>
      <a className="back-link" href="/">
        Все хакатоны
      </a>
      <ErrorLine error={error} />
      {e && (
        <>
          <article className={`detail event-detail theme-${eventTheme(e)}`}>
            <header className="event-detail-heading">
              <div className="event-detail-meta">
                <span>
                  {(
                    {
                      online: "Онлайн",
                      offline: "Офлайн",
                      hybrid: "Гибрид",
                    } as Record<string, string>
                  )[e.format] || "Хакатон"}
                </span>
                <span>·</span>
                <span>{eventSource(e)}</span>
                {status(e.publication_status)}
              </div>
              <h1>{e.title}</h1>
              {e.organizer &&
                !/^(nil+l?|null|none|n\/a|undefined|-)$/i.test(
                  e.organizer.trim(),
                ) && <div className="event-organizer">{e.organizer}</div>}
              <div className="tags">
                {displayTags(e).map((t: string) => (
                  <span key={t}>{t}</span>
                ))}
              </div>
              <EventMark variant={eventTheme(e)} />
            </header>
            <section className="event-detail-description">
              <h2>О хакатоне</h2>
              <p className="preserve">
                {e.description ||
                  "Описание временно недоступно. Подробности — на официальной странице."}
              </p>
            </section>
            <aside className="event-detail-aside" aria-label="Сроки и участие">
              <EventFacts event={e} />
              <a
                className="primary-link"
                href={e.official_url}
                target="_blank"
                rel="noreferrer"
              >
                Сайт организатора
              </a>
              <small>Время по Москве (UTC+3).</small>
            </aside>
          </article>
          <div className="section-top">
            <h2>Команды на событие{teams && ` · ${teams.length}`}</h2>
            {e.publication_status === "published" && (
              <a className="primary-link" href={createTeamHref(user, id)}>
                Создать команду +
              </a>
            )}
          </div>
          <div className="cards">
            {teams?.map((t: Row) => (
              <a className="event-card" href={`/teams/${t.id}`} key={t.id}>
                {status(t.recruitment_status)}
                <h3>{t.name}</h3>
                <p>{t.description}</p>
                <small>
                  Участников: {t.member_count} · Набор до {date(t.deadline)}
                </small>
              </a>
            ))}
          </div>
          {teams?.length === 0 && (
            <p className="empty">Команд пока нет. Станьте первым капитаном.</p>
          )}
        </>
      )}
    </>
  );
}
function MyTeams() {
  const { value, error } = useLoad("/me/teams", true);
  return (
    <>
      <div className="section-top">
        <h1>Мои команды</h1>
        <a className="primary-link" href="/teams/new">
          + Создать команду
        </a>
      </div>

      <ErrorLine error={error} />
      <div className="cards">
        {value?.map((t: Row) => (
          <a className="event-card" key={t.id} href={`/teams/${t.id}`}>
            <div className="section-top">
              {status(t.status)}
              <PendingCount count={t.pending_count ?? 0} />
            </div>
            <h3>{t.name || "Без названия"}</h3>
            <p>{t.description}</p>
          </a>
        ))}
      </div>
      {value?.length === 0 && (
        <p className="empty">
          Выберите <a href="/">хакатон</a>, чтобы создать команду или
          присоединиться.
        </p>
      )}
    </>
  );
}
function SearchSelect({
  name,
  label,
  options,
  value,
  onChange,
}: {
  name: string;
  label: string;
  options: string[];
  value?: string;
  onChange?: (s: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const root = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const id = useId();
  useEffect(() => {
    if (!open) return;
    const outside = (event: MouseEvent) => {
      if (event.target instanceof Node && !root.current?.contains(event.target))
        setOpen(false);
    };
    document.addEventListener("mousedown", outside);
    return () => document.removeEventListener("mousedown", outside);
  }, [open]);
  const choices = options.filter((role) =>
    role.toLocaleLowerCase().includes(query.toLocaleLowerCase()),
  );
  return (
    <div
      ref={root}
      className="compact-role-picker"
      role="group"
      aria-label={label}
      onKeyDown={(e) => {
        if (e.key === "Escape" && open) {
          e.preventDefault();
          setOpen(false);
          trigger.current?.focus();
        }
      }}
    >
      <span className="role-label">{label}</span>
      <input type="hidden" name={name} value={value || ""} />
      <div className="role-current">
        <strong>{value || "Роль не выбрана"}</strong>
        <button
          ref={trigger}
          className="secondary"
          type="button"
          aria-expanded={open}
          aria-controls={id}
          onClick={() => {
            setOpen(!open);
            setQuery("");
          }}
        >
          Сменить роль
        </button>
      </div>
      {open && (
        <div className="role-popover" id={id}>
          <label>
            Поиск роли
            <input
              type="search"
              autoFocus
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Введите название роли"
              onKeyDown={(e) => {
                if (e.key === "Enter") e.preventDefault();
              }}
            />
          </label>
          <div className="role-options">
            {choices.map((role) => (
              <button
                type="button"
                key={role}
                aria-pressed={value === role}
                onClick={() => {
                  onChange?.(role);
                  setOpen(false);
                  setQuery("");
                  trigger.current?.focus();
                }}
              >
                {role}
                {value === role && <span aria-hidden="true">✓</span>}
              </button>
            ))}
          </div>
          {choices.length === 0 && (
            <small role="status">Роль не найдена.</small>
          )}
        </div>
      )}
    </div>
  );
}
function Openings({ dict, value = [] }: { dict: Row; value?: Row[] }) {
  const [seats, setSeats] = useState<Row[]>(() =>
    value
      .filter((v) => v.status !== "filled")
      .map((v) => ({ ...v, key: v.id })),
  );
  const [expanded, setExpanded] = useState<string | null>(null);
  function update(key: string, patch: Row) {
    setSeats((v) => v.map((s) => (s.key === key ? { ...s, ...patch } : s)));
  }
  return (
    <fieldset className="vacancy-editor">
      <legend>Кого ищем в команду</legend>
      <small>
        Одна вакансия — одно свободное место. Вы и текущие участники уже учтены
        в составе.
      </small>
      <input
        type="hidden"
        name="vacancies"
        value={JSON.stringify(
          seats.map(({ id, role, tasks, skills }) => ({
            id: id ?? "",
            role,
            tasks: tasks ?? "",
            skills: skills ?? [],
          })),
        )}
      />
      {seats.map((seat, i) => (
        <div className="vacancy-edit" key={seat.key}>
          <button
            type="button"
            className="vacancy-toggle"
            aria-expanded={expanded === seat.key}
            aria-controls={`vacancy-${seat.key}`}
            onClick={() => setExpanded(expanded === seat.key ? null : seat.key)}
          >
            Вакансия {i + 1} — {seat.role || "выберите роль"}
            <span aria-hidden="true">{expanded === seat.key ? "−" : "+"}</span>
          </button>
          <div
            id={`vacancy-${seat.key}`}
            hidden={expanded !== seat.key}
            className="vacancy-edit-body"
          >
            <div className="section-top">
              <strong>Вакансия {i + 1}</strong>
              {seat.invitation_count > 0 ? (
                <span className="badge offered">
                  Есть приглашения · условия сохранены
                </span>
              ) : (
                <button
                  className="secondary"
                  type="button"
                  aria-label={`Удалить вакансию ${i + 1}`}
                  onClick={() =>
                    setSeats(seats.filter((v) => v.key !== seat.key))
                  }
                >
                  Удалить
                </button>
              )}
            </div>
            {seat.invitation_count > 0 ? (
              <>
                <strong>{seat.role}</strong>
                {seat.tasks && <p>{seat.tasks}</p>}
                <div className="tags">
                  {seat.skills?.map((v: string) => (
                    <span key={v}>{v}</span>
                  ))}
                </div>
              </>
            ) : (
              <>
                <SearchSelect
                  name={`seat-role:${seat.key}`}
                  label="Роль"
                  options={dict.roles}
                  value={seat.role}
                  onChange={(role) => update(seat.key, { role })}
                />
                <label>
                  Задачи
                  <textarea
                    rows={2}
                    value={seat.tasks ?? ""}
                    onChange={(e) =>
                      update(seat.key, { tasks: e.target.value })
                    }
                  />
                </label>
                <VacancySkills
                  dict={dict}
                  seat={seat}
                  change={(skills) => update(seat.key, { skills })}
                />
              </>
            )}
          </div>
        </div>
      ))}
      <button
        className="secondary"
        type="button"
        onClick={() => {
          const invalid = seats.find((v) => !v.role);
          if (invalid) {
            setExpanded(invalid.key);
            return;
          }
          const key = crypto.randomUUID();
          setSeats([...seats, { key, role: "", skills: [] }]);
          setExpanded(key);
        }}
      >
        + Добавить вакансию
      </button>
    </fieldset>
  );
}
function VacancySkills({
  dict,
  seat,
  change,
}: {
  dict: Row;
  seat: Row;
  change: (v: string[]) => void;
}) {
  return (
    <SkillPicker
      name={`seat-skills:${seat.key}`}
      label="Желаемые навыки"
      showHint={false}
      options={dict.skills}
      value={seat.skills}
      onChange={change}
    />
  );
}
function vacancies(f: FormData) {
  return JSON.parse(text(f, "vacancies") || "[]");
}
function SelectedEvent({ id }: { id: string }) {
  const { value, error } = useLoad(`/events/${encodeURIComponent(id)}`);
  return (
    <div className="notice">
      <small>Команда для хакатона</small>
      {value && (
        <div>
          <a href={`/events/${encodeURIComponent(id)}`}>
            <strong>{value.title}</strong>
          </a>{" "}
          · {eventDate(value)}
        </div>
      )}
      <ErrorLine error={error} />
    </div>
  );
}
function RecruitmentDeadline({
  eventID,
  value,
}: {
  eventID: string;
  value?: string;
}) {
  const { value: event, error } = useLoad(
    eventID ? `/events/${encodeURIComponent(eventID)}` : "",
  );
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 30000);
    return () => clearInterval(timer);
  }, []);
  const min = localDate(new Date(Math.ceil(now / 60000) * 60000).toISOString());
  const upper = [event?.registration_deadline_at, event?.end_at]
    .filter(Boolean)
    .map((s: string) => new Date(s).getTime());
  const max = upper.length
    ? localDate(new Date(Math.min(...upper)).toISOString())
    : undefined;
  const initial =
    value ||
    new Date(Math.min(Date.now() + 7 * 86400000, ...upper)).toISOString();
  return (
    <div>
      <Field
        key={`${eventID}:${max ?? "unknown"}`}
        name="deadline"
        label="Набор до (ваше местное время)"
        type="datetime-local"
        value={localDate(initial)}
        min={min}
        max={max}
      />
      {eventID && !event && !error && (
        <small role="status">Проверяем сроки хакатона…</small>
      )}
      {event && (
        <small>
          {event.registration_deadline_at
            ? `Не позже окончания регистрации: ${date(event.registration_deadline_at)}`
            : "Источник не указал срок регистрации. Проверьте его на официальной странице."}
        </small>
      )}
      <ErrorLine error={error} />
    </div>
  );
}
function NewTeam({ dict }: { dict: Row }) {
  const [event, setEvent] = useState(
    new URLSearchParams(location.search).get("event") ?? "",
  );
  const fixedEvent = new URLSearchParams(location.search).get("event");
  const { value: profile } = useLoad("/me/profile");
  if (!profile) return <p role="status">Загружаем профиль…</p>;
  if (!profile.skills?.length)
    return (
      <section className="auth-gate">
        <h1>Добавьте свои навыки</h1>
        <p>Это поможет найти участников, которые дополнят вашу команду.</p>
        <a
          className="primary-link"
          href={`/me/profile?next=${encodeURIComponent(location.pathname + location.search)}`}
        >
          Заполнить профиль →
        </a>
      </section>
    );
  return (
    <>
      <h1>Соберите свою команду</h1>
      {event && <SelectedEvent id={event} />}
      <Form
        className="team-create-form"
        button="Создать команду"
        submit={async (f) => {
          if (!text(f, "deadline")) throw new Error("Укажите срок набора");
          const payload = {
            name: text(f, "name"),
            description: text(f, "description"),
            requirements: text(f, "requirements"),
            captain_role: text(f, "captain_role"),
            event_id: event || text(f, "event_id"),
            deadline: text(f, "deadline")
              ? new Date(text(f, "deadline")).toISOString()
              : new Date(Date.now() + 7 * 86400000).toISOString(),
            vacancies: vacancies(f),
            team_allowed: f.has("team_allowed"),
          };
          const result = await api("/teams", payload);
          location.href = `/teams/${result.id}`;
        }}
      >
        <div className="form-columns">
          <section className="form-section">
            <h2>О команде</h2>
            {!fixedEvent && <EventSelect value={event} onChange={setEvent} />}
            <Field name="name" label="Название" required />
            <Area name="description" label="Идея и описание" required />
            <Area name="requirements" label="Что важно для участия" required />
          </section>
          <section className="form-section">
            <h2>Состав и вакансии</h2>
            <Select
              name="captain_role"
              label="Ваша роль в составе"
              options={dict.roles}
            />
            <RecruitmentDeadline key={event} eventID={event} />
            <Openings dict={dict} />
          </section>
        </div>
        <label className="checkbox">
          <input type="checkbox" name="team_allowed" required />Я проверил
          правила: командное участие разрешено, размер состава соответствует
          условиям
        </label>
      </Form>
    </>
  );
}
function TeamPage({
  id,
  user,
  dict,
}: {
  id: string;
  user: Row | null;
  dict: Row;
}) {
  const { value: t, error, load } = useLoad(`/teams/${id}`, true);
  const captain = t?.captain_id === user?.id && t?.status !== "cancelled";
  const member = t?.members?.some((m: Row) => m.id === user?.id);
  const frozen = t?.events?.some((ev: Row) => ev.status === "finalized");
  const [showEdit, setShowEdit] = useState(false);
  return (
    <>
      <ErrorLine error={error} />
      {t && (
        <>
          <article className="detail team-detail">
            <div className="section-top">
              {status(t.status)}
              {captain && (
                <button
                  className="secondary"
                  onClick={() => setShowEdit(!showEdit)}
                >
                  {showEdit ? "Завершить редактирование" : "Редактировать"}
                </button>
              )}
            </div>
            <h1>{t.name || "Команда"}</h1>
            <div className="team-summary-grid">
              <section>
                <p className="lead preserve">{t.description}</p>
                {t.requirements && (
                  <>
                    <h2>Что важно для участия</h2>
                    <p className="preserve">{t.requirements}</p>
                  </>
                )}
                {frozen && (
                  <p className="notice">
                    Состав подтверждён. Участники, роли и условия набора
                    зафиксированы; можно изменить описание команды.
                  </p>
                )}
              </section>
              <aside>
                <h2>Люди в команде</h2>
                <div className="members">
                  {t.members.map((m: Row) => (
                    <div className="member" key={m.id}>
                      <a href={`/profiles/${m.id}`}>
                        <strong>{m.name}</strong>
                      </a>
                      <span>
                        {m.role}
                        {m.id === t.captain_id ? " · капитан" : ""}
                      </span>
                      {m.contact !== null && m.contact !== undefined && (
                        <span className="contact">
                          {m.contact
                            ? `Связаться: ${m.contact}`
                            : "Контакт не указан"}
                        </span>
                      )}
                      {captain && showEdit && !frozen && m.id !== user?.id && (
                        <div className="inline">
                          <Button
                            confirmMessage={
                              "Исключить участника из общего состава?"
                            }
                            danger
                            run={async () => {
                              await api(
                                `/teams/${id}/members/${m.id}/remove`,
                                {},
                              );
                              await load();
                            }}
                          >
                            Исключить
                          </Button>
                          <Button
                            confirmMessage={
                              "Передать капитанство этому участнику?"
                            }
                            run={async () => {
                              await api(`/teams/${id}/transfer`, {
                                user_id: m.id,
                              });
                              location.reload();
                            }}
                          >
                            Передать капитанство
                          </Button>
                        </div>
                      )}
                      {captain && showEdit && !frozen && m.id === user?.id && (
                        <Form
                          button="Сменить роль"
                          submit={async (f) => {
                            await api(
                              `/teams/${id}/members/${m.id}/role`,
                              data(f),
                            );
                            await load();
                          }}
                        >
                          <Select
                            name="role"
                            label="Роль"
                            options={dict.roles}
                            value={m.role}
                          />
                        </Form>
                      )}
                    </div>
                  ))}
                </div>
                {member && !captain && !frozen && (
                  <Button
                    confirmMessage={
                      "Покинуть общий состав команды на всех событиях?"
                    }
                    danger
                    run={async () => {
                      await api(`/teams/${id}/leave`, {});
                      location.reload();
                    }}
                  >
                    Покинуть команду
                  </Button>
                )}
              </aside>
            </div>
          </article>
          {captain && !showEdit && !frozen && (
            <TeamApplications id={id} frozen={frozen} />
          )}
          <div className="team-layout">
            <div className="team-events">
              {t.events.map((ev: Row) => (
                <section className="event-part" key={ev.event_id}>
                  <a href={`/events/${encodeURIComponent(ev.event_id)}`}>
                    <h2>{ev.event_title}</h2>
                  </a>
                  {status(ev.status)}
                  {!frozen && <p>Набор до {date(ev.deadline)}</p>}
                  {ev.status === "recruiting" &&
                    new Date(ev.deadline).getTime() <= Date.now() && (
                      <p className="notice">
                        Срок набора истёк. Новые заявки закрыты; капитан может
                        рассмотреть ранее поданные.
                      </p>
                    )}
                  {!member &&
                    ev.status === "recruiting" &&
                    ev.openings.every((o: Row) => o.available === 0) && (
                      <p className="notice">
                        Свободных мест сейчас нет: они заняты участниками
                        команды.
                      </p>
                    )}
                  {ev.status === "finalized" && (
                    <div className="notice">
                      <strong>Подтверждённый состав</strong>
                      {ev.confirmed_roster?.map((m: Row) => (
                        <p key={m.id}>
                          {m.name} · {m.role}
                        </p>
                      ))}
                    </div>
                  )}
                  {!frozen && !showEdit && (
                    <VacancyGroups
                      ev={ev}
                      team={id}
                      user={user}
                      member={member}
                      reload={load}
                    />
                  )}
                  {captain &&
                    showEdit &&
                    !frozen &&
                    ev.status === "recruiting" && (
                      <>
                        <Form
                          className="recruitment-edit-form"
                          title="Настройки набора"
                          submit={async (f) => {
                            await api(
                              `/teams/${id}/events/${encodeURIComponent(ev.event_id)}`,
                              {
                                deadline: new Date(
                                  text(f, "deadline"),
                                ).toISOString(),
                                vacancies: vacancies(f),
                              },
                              "PATCH",
                            );
                            await load();
                          }}
                        >
                          <RecruitmentDeadline
                            eventID={ev.event_id}
                            value={ev.deadline}
                          />
                          <Openings dict={dict} value={ev.vacancies} />
                        </Form>
                      </>
                    )}
                  {captain && ev.status === "recruiting" && (
                    <>
                      {" "}
                      <Button
                        confirmMessage="Подтвердить состав и закрыть набор без возможности повторного открытия?"
                        run={async () => {
                          await api(
                            `/teams/${id}/events/${encodeURIComponent(ev.event_id)}/finalize`,
                            {},
                          );
                          await load();
                        }}
                      >
                        Подтвердить состав
                      </Button>
                    </>
                  )}
                </section>
              ))}
            </div>
          </div>
          {captain && (
            <>
              {showEdit && (
                <>
                  <div className="team-edit-columns">
                    <Form
                      className="team-card-editor"
                      title="Карточка команды"
                      submit={async (f) => {
                        await api(
                          `/teams/${id}`,
                          frozen
                            ? { description: text(f, "description") }
                            : data(f),
                          "PATCH",
                        );
                        await load();
                      }}
                    >
                      <div className={frozen ? "" : "form-columns"}>
                        <section className="form-section">
                          {!frozen && (
                            <Field
                              name="name"
                              label="Название"
                              value={t.name}
                            />
                          )}
                          <Area
                            name="description"
                            label="Описание"
                            value={t.description}
                          />
                        </section>
                        {!frozen && (
                          <section className="form-section">
                            <Area
                              name="requirements"
                              label="Требования"
                              value={t.requirements}
                            />
                          </section>
                        )}
                      </div>
                    </Form>
                  </div>
                </>
              )}
              {showEdit && (
                <Button
                  confirmMessage={
                    "Расформировать команду и закрыть все её наборы?"
                  }
                  danger
                  run={async () => {
                    await api(`/teams/${id}/cancel`, {});
                    location.href = "/me/teams";
                  }}
                >
                  Расформировать команду
                </Button>
              )}
            </>
          )}
        </>
      )}
    </>
  );
}
function VacancyGroups({
  ev,
  team,
  user,
  member,
  reload,
}: {
  ev: Row;
  team: string;
  user: Row | null;
  member: boolean;
  reload: () => Promise<unknown>;
}) {
  const groups = Array.from(
    new Set<string>(
      ev.vacancies
        ?.filter(
          (v: Row) => !v.id.startsWith("member:") || v.status !== "filled",
        )
        .map((v: Row) => v.role) ?? [],
    ),
  );
  return (
    <div className="vacancies">
      {groups.map((role) => {
        const seats = ev.vacancies.filter(
          (v: Row) =>
            v.role === role &&
            (!v.id.startsWith("member:") || v.status !== "filled"),
        );
        const available = seats.filter((v: Row) => v.status === "available");
        return (
          <details className="vacancy-group" key={role}>
            <summary>
              <strong>{role}</strong>
              <span>
                {available.length} из {seats.length} свободных мест
              </span>
              <i aria-hidden="true">⌄</i>
            </summary>
            <div className="vacancy-group-body">
              {seats.map((v: Row, i: number) => {
                const mine = ev.my_applications?.find(
                  (a: Row) =>
                    a.vacancy_id === v.id &&
                    ["pending", "offered", "accepted"].includes(a.status),
                );
                const canApply =
                  !member &&
                  !ev.event_ended &&
                  !mine &&
                  ev.status === "recruiting" &&
                  v.status === "available" &&
                  new Date(ev.deadline).getTime() > Date.now();
                return (
                  <section className="vacancy-place" key={v.id}>
                    <div className="vacancy-description">
                      <div>
                        <h3>
                          {seats.length > 1 ? `Место ${i + 1}` : "Задачи"}
                        </h3>
                        <p>{v.tasks || "Задачи можно обсудить с капитаном."}</p>
                        <small>
                          {v.status === "reserved"
                            ? "Есть приглашения кандидатам"
                            : v.status === "filled"
                              ? "Место занято"
                              : "Место открыто"}
                        </small>
                      </div>
                      <div>
                        <h3>Желаемые навыки</h3>
                        <div className="tags">
                          {v.skills?.length ? (
                            v.skills.map((skill: string) => (
                              <span key={skill}>{skill}</span>
                            ))
                          ) : (
                            <small>
                              Капитан не указал отдельные требования к навыкам.
                            </small>
                          )}
                        </div>
                      </div>
                    </div>
                    {!member && mine && (
                      <p className="notice">
                        Ваша заявка: {labels[mine.status]}.{" "}
                        <a href="/me/applications">Открыть заявки →</a>
                      </p>
                    )}
                    {canApply && (
                      <Gate user={user}>
                        <Form
                          className="vacancy-application"
                          button="Подать заявку"
                          submit={async (f) => {
                            await api(`/teams/${team}/applications`, {
                              event_id: ev.event_id,
                              vacancy_id: v.id,
                              message: text(f, "message"),
                            });
                            await reload();
                          }}
                        >
                          <p>
                            Отклик на вакансию «{role}»
                            {seats.length > 1 ? ` · место ${i + 1}` : ""}.
                            Расскажите о подходящем опыте и вкладе в команду.
                            Для другой вакансии можно отправить отдельную
                            заявку.
                          </p>
                          <Area name="message" label="Ваш отклик" />
                        </Form>
                      </Gate>
                    )}
                  </section>
                );
              })}
            </div>
          </details>
        );
      })}
    </div>
  );
}
function localDate(s: string) {
  const d = new Date(s);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}
function EventSelect({
  value: selected,
  onChange,
}: {
  value: string;
  onChange: (value: string) => void;
}) {
  const [query, setQuery] = useState("");
  const [search, setSearch] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => setSearch(query), 250);
    return () => clearTimeout(timer);
  }, [query]);
  const { value, error } = useLoad(
    `/events?limit=50&q=${encodeURIComponent(search)}`,
  );
  return (
    <>
      <label>
        Найти событие
        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Введите часть названия хакатона"
        />
      </label>
      <ErrorLine error={error} />
      <label>
        Событие
        <select
          name="event_id"
          required
          value={selected}
          onChange={(e) => onChange(e.target.value)}
        >
          <option value="">Выберите</option>
          {selected && !value?.events.some((e: Row) => e.id === selected) && (
            <option value={selected}>Выбранный хакатон</option>
          )}
          {value?.events.map((e: Row) => (
            <option value={e.id} key={e.id}>
              {e.title}
            </option>
          ))}
        </select>
      </label>
      {value?.count > 50 && (
        <small>
          Показаны первые 50 из {value.count}. Уточните название для поиска.
        </small>
      )}
      {value?.events.length === 0 && (
        <p>Событие не найдено. Измените запрос.</p>
      )}
    </>
  );
}

function TeamApplications({
  id,
  frozen = false,
}: {
  id: string;
  frozen?: boolean;
}) {
  const { value, error, load } = useLoad(`/teams/${id}/applications`, true);
  const pending = value?.filter((app: Row) => app.status === "pending") ?? [];
  return (
    <section>
      <div className="section-top">
        <h2>Заявки в команду</h2>
        <PendingCount count={pending.length} />
      </div>
      <ErrorLine error={error} />
      {value && pending.length === 0 && <p>Новых заявок пока нет.</p>}
      {pending.map((app: Row) => (
        <article className="application" key={app.id}>
          <div className="section-top">
            <a href={`/profiles/${app.user_id}`}>{app.profile.name}</a>
            {status(app.status)}
          </div>
          <h3>Вакансия: {app.vacancy_role}</h3>
          {app.vacancy_tasks && <p className="preserve">{app.vacancy_tasks}</p>}
          <p className="preserve">{app.message}</p>
          {app.profile.experience && <p>{app.profile.experience}</p>}
          <small>{app.profile.skills?.join(", ")}</small>
          {!frozen && (
            <>
              <div className="inline application-decision-actions">
                <Button
                  run={async () => {
                    await api(`/applications/${app.id}/offer`, {});
                    await load();
                  }}
                >
                  Принять
                </Button>
                <Button
                  danger
                  run={async () => {
                    await api(`/applications/${app.id}/reject`, {});
                    await load();
                  }}
                >
                  Отклонить
                </Button>
              </div>
              <small>
                Приглашение действует 48 часов. Можно пригласить нескольких
                кандидатов: место получит первый подтвердивший вступление.
              </small>
            </>
          )}
        </article>
      ))}
    </section>
  );
}
function Applications() {
  const { value, error, load } = useLoad("/me/applications", true);
  const [tab, setTab] = useState(() =>
    new URLSearchParams(location.search).get("view") === "archive"
      ? "archive"
      : "active",
  );
  const visible =
    value?.filter(
      (app: Row) => Boolean(app.archived) === (tab === "archive"),
    ) ?? [];
  function selectTab(next: string) {
    setTab(next);
    const url = new URL(location.href);
    url.searchParams.set("view", next);
    history.replaceState(null, "", url);
  }
  return (
    <>
      <h1>Ваши заявки</h1>
      <p className="lead">
        Каждая заявка относится к одной вакансии. Подтверждённое вступление
        остаётся в активных до окончания события.
      </p>
      <div className="tabs" aria-label="Разделы заявок">
        {[
          ["active", "Активные"],
          ["archive", "Архивные"],
        ].map(([key, label]) => (
          <button
            key={key}
            className={tab === key ? "" : "secondary"}
            aria-pressed={tab === key}
            onClick={() => selectTab(key)}
          >
            {label} (
            {value?.filter(
              (a: Row) => Boolean(a.archived) === (key === "archive"),
            ).length ?? 0}
            )
          </button>
        ))}
      </div>
      <ErrorLine error={error} />
      {value && visible.length === 0 && (
        <p className="empty">
          {tab === "archive" ? (
            "Архивных заявок пока нет."
          ) : (
            <>
              Активных заявок пока нет. <a href="/">Найдите хакатон</a>.
            </>
          )}
        </p>
      )}
      {visible.map((app: Row) => (
        <article className="application" key={app.id}>
          <div className="section-top">
            {app.team_url ? (
              <a href={app.team_url}>
                <h2>{app.team_name}</h2>
              </a>
            ) : (
              <h2>{app.team_name}</h2>
            )}
            {status(app.status)}
          </div>
          <p>
            <strong>Вакансия: {app.vacancy_role || app.roles?.[0]}</strong>
            {app.event_title && <> · {app.event_title}</>}
          </p>
          {app.vacancy_tasks && <p>{app.vacancy_tasks}</p>}
          <p className="preserve">{app.message}</p>
          {(app.archive_reason || app.reason) && (
            <p>{app.archive_reason || app.reason}</p>
          )}
          {!app.archived && app.status === "offered" && (
            <>
              <p>
                Приглашение действует до {date(app.offered_until)}
                <br />
                <Countdown until={app.offered_until} />
                <br />
                Место получит кандидат, который первым подтвердит вступление.
              </p>
              <Button
                run={async () => {
                  await api(`/applications/${app.id}/confirm`, {});
                  await load();
                }}
              >
                Подтвердить вступление
              </Button>
            </>
          )}
          {!app.archived && app.status === "pending" && (
            <details>
              <summary>Изменить сообщение</summary>
              <Form
                submit={async (f) => {
                  await api(`/applications/${app.id}/edit`, {
                    message: text(f, "message"),
                  });
                  await load();
                }}
              >
                <Area name="message" label="Сообщение" value={app.message} />
              </Form>
            </details>
          )}
          {app.can_withdraw && (
            <Button
              run={async () => {
                await api(`/applications/${app.id}/withdraw`, {});
                await load();
              }}
            >
              Отозвать заявку
            </Button>
          )}
          {app.archived && (
            <Button
              danger
              confirmMessage="Удалить эту заявку из вашего архива?"
              run={async () => {
                await api(`/applications/${app.id}`, {}, "DELETE");
                await load();
              }}
            >
              Удалить из архива
            </Button>
          )}
        </article>
      ))}
    </>
  );
}
function Admin() {
  const allowed = ["imports", "duplicates", "events", "lab"];
  const [tab, setTab] = useState(() => {
    const value = new URLSearchParams(location.search).get("tab") || "imports";
    return allowed.includes(value) ? value : "imports";
  });
  function selectTab(value: string) {
    setTab(value);
    const url = new URL(location.href);
    url.searchParams.set("tab", value);
    url.searchParams.delete("scope");
    history.replaceState(null, "", url);
  }
  return (
    <>
      <h1>Управление каталогом</h1>
      <div className="tabs" aria-label="Разделы администратора">
        {[
          ["imports", "Импорт"],
          ["duplicates", "Похожие события"],
          ["events", "События"],
          ["lab", "Лаборатория источников"],
        ].map(([key, name]) => (
          <button
            className={tab === key ? "" : "secondary"}
            aria-pressed={tab === key}
            key={key}
            onClick={() => selectTab(key)}
          >
            {name}
          </button>
        ))}
      </div>
      {tab === "imports" ? (
        <ImportAdmin />
      ) : tab === "duplicates" ? (
        <DuplicateAdmin />
      ) : tab === "lab" ? (
        <SourceLaboratory />
      ) : (
        <EventAdmin />
      )}
    </>
  );
}
function ImportAdmin() {
  const sources = useLoad("/admin/sources", true);
  const runs = useLoad("/admin/import-runs", true);
  return (
    <>
      <div className="section-top">
        <h2>Источники каталога</h2>
        <Button
          run={async () => {
            await api("/admin/imports", {});
            await sources.load();
          }}
        >
          Обновить все источники
        </Button>
      </div>
      <p>
        У каждого источника — последний результат, число карточек и причина
        сбоя. При ошибке сохранённые события остаются в каталоге. Возможные
        совпадения ждут решения в разделе «Похожие события».
      </p>
      <ErrorLine error={sources.error || runs.error} />
      <div className="cards">
        {sources.value?.map((s: Row) => {
          const run = runs.value?.find((r: Row) => r.source_id === s.id);
          const result = run?.data?.result;
          return (
            <article className="event-card source-card" key={s.id}>
              <div className="section-top">
                <h3>{s.name}</h3>
                {status(s.status)}
              </div>
              <dl className="source-facts">
                <div>
                  <dt>Последняя попытка</dt>
                  <dd>{date(s.last_attempt_at)}</dd>
                </div>
                <div>
                  <dt>Последний успех</dt>
                  <dd>{date(s.last_success_at)}</dd>
                </div>
                <div>
                  <dt>Принято / отклонено</dt>
                  <dd>
                    {result?.valid_count ?? s.valid_count ?? 0} /{" "}
                    {result?.rejected?.length ?? s.rejected_count ?? 0}
                  </dd>
                </div>
              </dl>
              {s.last_error && <p className="error">{s.last_error}</p>}
              {result?.warnings?.length > 0 && (
                <details>
                  <summary>Предупреждения ({result.warnings.length})</summary>
                  <ul>
                    {result.warnings.map((w: string, i: number) => (
                      <li key={i}>{w}</li>
                    ))}
                  </ul>
                </details>
              )}
              {s.enabled !== false && (
                <Button
                  run={async () => {
                    await api("/admin/imports", { source: s.id });
                    await sources.load();
                  }}
                >
                  Обновить источник
                </Button>
              )}
            </article>
          );
        })}
      </div>
    </>
  );
}
function SourceLaboratory() {
  const sources = useLoad("/admin/sources");
  const [report, setReport] = useState<Row | null>(null);
  return (
    <>
      <h2>Лаборатория источников</h2>
      <p className="lead">
        Проверьте обработку ошибок и восстановление импорта на изолированных
        данных.
      </p>
      <div className="notice">
        Эти проверки не изменяют рабочие источники и объявления. HTTP-адаптеры
        получают локальные тестовые ответы; браузерные источники проверяются на
        границе адаптера. Это не проверка доступности реального сайта.
      </div>
      <div className="form-columns">
        <Form
          title="Сценарий проверки"
          button="Запустить проверку"
          submit={async (f) => setReport(await api("/admin/lab", data(f)))}
        >
          <label>
            Источник
            <select name="source_id" required>
              <option value="">Выберите источник</option>
              {sources.value?.map((s: Row) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            Сценарий
            <select name="scenario" defaultValue="unavailable">
              <option value="unavailable">
                Источник недоступен — HTTP 503
              </option>
              <option value="forbidden">Доступ запрещён — HTTP 403</option>
              <option value="rate_limited">Лимит запросов — HTTP 429</option>
              <option value="timeout">Тайм-аут ответа</option>
              <option value="changed_format">Изменился формат ответа</option>
              <option value="changed_field">
                Изменилось обязательное поле
              </option>
              <option value="invalid_event">Некорректная карточка</option>
              <option value="empty">Пустой ответ</option>
              <option value="recovery">Восстановление после сбоя</option>
            </select>
          </label>
        </Form>
        <section className="lab-result" aria-live="polite">
          {report ? (
            <>
              <h2>
                {report.passed ? "Проверка пройдена" : "Проверьте результат"}
              </h2>
              <p>{report.mode}</p>
              <p>{report.explanation}</p>
              <ul className="lab-checks">
                {report.checks?.map((c: Row) => (
                  <li key={c.label} className={c.passed ? "success" : "error"}>
                    {c.passed ? "✓" : "×"} {c.label}
                  </li>
                ))}
              </ul>
              {report.error && (
                <p className="notice">Смоделированная ошибка: {report.error}</p>
              )}
              <details>
                <summary>Технический отчёт</summary>
                <pre>{JSON.stringify(report, null, 2)}</pre>
              </details>
            </>
          ) : (
            <p className="empty">
              Выберите источник и тип сбоя. Здесь появятся результат и проверки
              сохранности данных.
            </p>
          )}
        </section>
      </div>
      <details className="lab-custom">
        <summary>Проверить карточку нового источника</summary>
        <p>
          Вставьте JSON нормализованного события нового адаптера. Проверяется
          контракт, без публикации в каталог.
        </p>
        <Form
          button="Проверить контракт"
          submit={async (f) =>
            setReport(
              await api("/admin/lab/validate", {
                event: JSON.parse(text(f, "event")),
              }),
            )
          }
        >
          <Area
            name="event"
            label="JSON события"
            value={JSON.stringify(
              {
                title: "Новый хакатон",
                official_url: "https://example.org/hackathon",
                start_precision: "date",
              },
              null,
              2,
            )}
          />
        </Form>
      </details>
      <p>
        <a href="/admin?tab=events&scope=test">Тестовые объявления →</a>
      </p>
    </>
  );
}
function DuplicateAdmin() {
  const { value, error, load } = useLoad("/admin/duplicates", true);
  return (
    <>
      <h2>Проверка похожих мероприятий</h2>
      <p>
        Карточки сгруппированы по связанным совпадениям. Совпадение — повод для
        проверки, а не доказательство дубля. Сравните источники, даты и
        описание.
      </p>
      <ErrorLine error={error} />
      {value?.length === 0 && (
        <p className="empty">Неразобранных совпадений нет.</p>
      )}
      {value?.map((group: Row) => (
        <article className="duplicate-group" key={group.id}>
          <h3>Группа из {group.cards.length} карточек</h3>
          <small>
            Решение применится ко всей группе. Существующие команды и заявки
            сохраняются при объединении.
          </small>
          <Form
            title="Сравнение источников"
            button="Объединить, оставив выбранную карточку"
            submit={async (f) => {
              await api(`/admin/duplicates/${group.id}/resolve`, {
                action: "merge",
                keep_id: text(f, "keep_id"),
              });
              await load();
            }}
          >
            <div className="comparison-grid">
              {group.cards.map((e: Row, index: number) => (
                <article className="comparison-card" key={e.id}>
                  <label className="choice">
                    <input
                      type="radio"
                      name="keep_id"
                      value={e.id}
                      defaultChecked={index === 0}
                      required
                    />
                    Оставить основной
                  </label>
                  <small>{e.source_name || e.source_id}</small>
                  <h3>{e.title}</h3>
                  <dl>
                    <dt>Начало</dt>
                    <dd>{eventDate(e)}</dd>
                    <dt>Окончание</dt>
                    <dd>{date(e.end_at)}</dd>
                    <dt>Регистрация до</dt>
                    <dd>{date(e.registration_deadline_at)}</dd>
                    <dt>Организатор</dt>
                    <dd>{e.organizer || "Не указан"}</dd>
                  </dl>
                  <p>{e.description || "Описание отсутствует"}</p>
                  <div className="tags">
                    {e.tags?.map((tag: string) => (
                      <span key={tag}>{tag}</span>
                    ))}
                  </div>
                  {e.comparison && (
                    <div className="match-reasons">
                      <strong>Почему предложено сравнение</strong>
                      <ul>
                        {e.comparison.reasons.map((reason: string) => (
                          <li key={reason}>{reason}</li>
                        ))}
                      </ul>
                      <small>
                        {e.comparison.dates} · Сходство названий{" "}
                        {Math.round(e.comparison.title_score * 100)}%
                      </small>
                      {!e.comparison.similar && (
                        <p>
                          По текущим правилам прямое совпадение с первой
                          карточкой не подтверждено; проверьте связи всей
                          группы.
                        </p>
                      )}
                    </div>
                  )}
                  <a href={e.official_url} target="_blank" rel="noreferrer">
                    Официальная страница ↗
                  </a>
                  <a href={e.source_url} target="_blank" rel="noreferrer">
                    Карточка источника ↗
                  </a>
                  <small className="technical-id">{e.id}</small>
                </article>
              ))}
            </div>
          </Form>
          <Button
            run={async () => {
              await api(`/admin/duplicates/${group.id}/resolve`, {
                action: "distinct",
              });
              await load();
            }}
          >
            Это разные события — одобрить все
          </Button>
        </article>
      ))}
    </>
  );
}

function EventEditor({
  base,
  close,
  saved,
}: {
  base: Row;
  close: () => void;
  saved: (isTest?: boolean) => Promise<unknown>;
}) {
  return (
    <Form
      className="event-editor"
      title={base.id ? "Редактировать событие" : "Новое событие"}
      actions={
        <button type="button" className="secondary" onClick={close}>
          Отмена
        </button>
      }
      submit={async (f) => {
        const fields: Row = {};
        for (const key of [
          "title",
          "description",
          "organizer",
          "prize_pool",
          "prize_status",
          "official_url",
          "source_url",
          "image_url",
          "start_precision",
          "format",
        ])
          fields[key] = text(f, key);
        fields.is_test = Boolean(base.is_test || f.has("is_test"));
        for (const key of [
          "start_at",
          "end_at",
          "registration_start_at",
          "registration_deadline_at",
        ])
          fields[key] = text(f, key)
            ? new Date(text(f, key)).toISOString()
            : null;
        fields.tags = text(f, "tags")
          .split(",")
          .map((v) => v.trim())
          .filter(Boolean);
        if (base.id)
          await api(
            `/admin/events/${encodeURIComponent(base.id)}`,
            { fields, status: base.is_test ? "hidden" : text(f, "status") },
            "PATCH",
          );
        else await api("/admin/events", fields);
        await saved(fields.is_test);
        close();
      }}
    >
      {base.is_test && (
        <p className="notice">
          Тестовое объявление видно только администраторам.
        </p>
      )}
      <div className="form-columns">
        <section className="form-section">
          <h3>О событии</h3>
          <Field name="title" label="Название" value={base.title} />
          <Area
            name="description"
            label="Описание хакатона"
            value={base.description}
            required={false}
          />
          <Field
            name="organizer"
            label="Организатор"
            value={base.organizer}
            required={false}
          />
          <Field
            name="official_url"
            label="Официальная ссылка"
            type="url"
            value={base.official_url}
          />
          <Field
            name="source_url"
            label="Ссылка на источник"
            type="url"
            value={base.source_url}
            required={false}
          />
          <Field
            name="image_url"
            label="Ссылка на изображение"
            type="url"
            value={base.image_url}
            required={false}
          />
          <Field
            name="tags"
            label="Темы через запятую"
            value={base.tags?.join(", ")}
            required={false}
          />
        </section>
        <section className="form-section">
          <h3>Даты и условия</h3>
          <p>
            Вводите время в часовом поясе вашего устройства. В карточке оно
            отображается в UTC+3.
          </p>
          {[
            ["registration_start_at", "Начало регистрации"],
            ["registration_deadline_at", "Окончание регистрации"],
            ["start_at", "Начало хакатона"],
            ["end_at", "Окончание приёма работ"],
          ].map(([key, label]) => (
            <Field
              key={key}
              name={key}
              label={label}
              type="datetime-local"
              value={base[key] ? localDate(base[key]) : ""}
              required={false}
            />
          ))}
          <Select
            name="start_precision"
            label="Точность начала хакатона"
            options={["date", "datetime", "month"]}
            value={base.start_precision || "date"}
          />
          <Select
            name="format"
            label="Формат"
            options={["online", "offline", "hybrid"]}
            value={base.format || "online"}
          />
          <Field
            name="prize_pool"
            label="Призовой фонд — сумма и валюта"
            value={base.prize_pool}
            required={false}
          />
          <label>
            Сведения о призах
            <select
              name="prize_status"
              defaultValue={base.prize_status || "unknown"}
            >
              <option value="unknown">Неизвестно</option>
              <option value="known">Указан</option>
              <option value="none">Не предусмотрен</option>
            </select>
          </label>
          {base.id && !base.is_test && (
            <Select
              name="status"
              label="Публикация"
              options={["published", "hidden", "archived"]}
              value={base.publication_status}
            />
          )}
        </section>
      </div>
      {!base.id && !base.is_test && (
        <label className="checkbox">
          <input type="checkbox" name="is_test" />
          Тестовое объявление — только для администратора
        </label>
      )}
    </Form>
  );
}
function EventAdmin() {
  const [scope, setScope] = useState(() =>
    new URLSearchParams(location.search).get("scope") === "test"
      ? "test"
      : "catalog",
  );
  const { value, error, load } = useLoad(`/admin/events?scope=${scope}`);
  const [edit, setEdit] = useState<Row | null>(null);
  function switchScope(value: string) {
    setScope(value);
    setEdit(null);
    const url = new URL(location.href);
    url.searchParams.set("scope", value);
    history.replaceState(null, "", url);
  }
  return (
    <>
      <div className="section-top">
        <h2>События</h2>
        <button
          type="button"
          className="secondary"
          onClick={() =>
            setEdit(edit && !edit.id ? null : { is_test: scope === "test" })
          }
        >
          {edit && !edit.id
            ? "Закрыть создание"
            : scope === "test"
              ? "+ Тестовое объявление"
              : "+ Добавить событие"}
        </button>
      </div>
      <div className="tabs" aria-label="Область событий">
        {[
          ["catalog", "Каталог"],
          ["test", "Тестовые объявления"],
        ].map(([key, label]) => (
          <button
            key={key}
            type="button"
            className={scope === key ? "" : "secondary"}
            aria-pressed={scope === key}
            onClick={() => switchScope(key)}
          >
            {label}
          </button>
        ))}
      </div>
      {scope === "test" && (
        <p className="notice">
          Эти объявления доступны только администраторам. Для проверки ошибок
          импорта откройте «Лабораторию источников».
        </p>
      )}
      <ErrorLine error={error} />
      {edit && !edit.id && (
        <EventEditor
          key="new"
          base={edit}
          close={() => setEdit(null)}
          saved={async (isTest) => {
            if (isTest && scope !== "test") switchScope("test");
            else await load();
          }}
        />
      )}
      <div className="admin-events">
        {value
          ?.filter((e: Row) => (scope === "test" ? e.is_test : !e.is_test))
          .map((e: Row) => (
            <article
              className={`event-card admin-event ${edit?.id === e.id ? "is-editing" : ""}`}
              key={e.id}
            >
              <div className="section-top">
                <div>
                  <small>{e.source_name || "Добавлено вручную"}</small>
                  <h3>{e.title}</h3>
                </div>
                {e.is_test ? (
                  <span className="badge">Тестовое объявление</span>
                ) : (
                  status(e.publication_status)
                )}
              </div>
              {edit?.id === e.id ? (
                <EventEditor
                  base={e}
                  close={() => setEdit(null)}
                  saved={async (isTest) => {
                    if (isTest && scope !== "test") switchScope("test");
                    else await load();
                  }}
                />
              ) : (
                <>
                  <p>
                    {e.description?.slice(0, 200) || "Описание не добавлено"}
                  </p>
                  <button
                    type="button"
                    className="secondary"
                    onClick={() => setEdit(e)}
                  >
                    Редактировать
                  </button>
                </>
              )}
            </article>
          ))}
      </div>
      {value?.length === 0 && <p className="empty">Событий пока нет.</p>}
    </>
  );
}
