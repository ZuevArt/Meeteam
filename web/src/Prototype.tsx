import {
  useEffect,
  useState,
  useId,
  useRef,
  type FormEvent,
  type ReactNode,
} from "react";
import "./prototype.css";
import "./ui-refinement.css";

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
  cancelled: "Отменена",
  active: "Опубликована",
  draft: "Черновик",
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
      })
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
}: {
  name: string;
  label: string;
  type?: string;
  value?: string;
  required?: boolean;
}) {
  return (
    <label>
      {label}
      <input name={name} type={type} defaultValue={value} required={required} />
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
}: {
  name: string;
  label: string;
  options: string[];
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
              placeholder="Например, React или Python"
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
                  const next = [...selected, v];
                  setSelected(next);
                  onChange?.(next);
                  setQuery("");
                  searchRef.current?.focus();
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
      <small>
        {selected.length
          ? `Выбрано: ${selected.length}`
          : "Выберите один или несколько вариантов из списка"}
      </small>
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
    <a href="/me/teams">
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
        ? "Резерв истёк"
        : `Осталось ${Math.floor(seconds / 3600)} ч ${Math.floor(seconds / 60) % 60} мин ${seconds % 60} сек`}
    </span>
  );
}
function Freshness({ event }: { event: Row }) {
  const v = event.last_seen_at;
  const hours =
    v && !v.startsWith("0001-")
      ? Math.max(0, Math.floor((Date.now() - new Date(v).getTime()) / 3600000))
      : null;
  return (
    <small
      className={`freshness ${hours === null || hours >= 48 ? "stale" : "fresh"}`}
      title={`Последнее наблюдение: ${date(v)} МСК`}
    >
      {hours === null
        ? "Свежесть не подтверждена"
        : hours < 1
          ? "Проверено менее часа назад"
          : hours < 48
            ? `Проверено ${hours} ч назад`
            : `Данные старше ${Math.floor(hours / 24)} дн.`}
    </small>
  );
}

function Form({
  children,
  submit,
  title,
  button = "Сохранить",
}: {
  children?: ReactNode;
  submit: (f: FormData) => Promise<unknown>;
  title?: string;
  button?: string;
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
      await submit(f);
      setSuccess(true);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка");
    } finally {
      setBusy(false);
    }
  }
  return (
    <form className="form-panel" onSubmit={handle}>
      {title && <h2>{title}</h2>}
      {children}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {success && (
        <p className="success" role="status">
          Готово
        </p>
      )}
      <button disabled={busy}>{busy ? "Сохраняем…" : button}</button>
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
        <a className="logo" href="/">
          mee<span>team</span>
          <i>●</i>
        </a>
        <nav aria-label="Основная навигация">
          <a href="/">Хакатоны</a>
          {user && (
            <>
              <TeamNav />
              <a href="/me/applications">Заявки</a>
              <a href="/me/profile">Профиль</a>
            </>
          )}
          {user?.role === "admin" && <a href="/admin">Администратор</a>}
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
              Войти →
            </a>
          )}
        </nav>
      </header>
      <main id="main-content">
        {!ready ? (
          <p>Загружаем…</p>
        ) : (
          <>
            <div className="eyebrow">ЛЮДИ · ИДЕИ · ХАКАТОНЫ</div>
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
        Meeteam · Найдите людей для следующего вызова
        <br />
        <small>
          Участие в команде Meeteam не заменяет регистрацию у организатора
          хакатона.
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
        Зарегистрироваться →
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
    api(path)
      .then((v) => {
        setValue(v);
        setError("");
      })
      .catch((e) => setError(e.message));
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
function Catalog({ user }: { user: Row | null }) {
  const params = new URLSearchParams(location.search);
  const offset = Number(params.get("offset") ?? 0);
  const { value, error } = useLoad(`/events?${params.toString()}`);
  const { value: facets } = useLoad("/event-filters");
  function page(n: number) {
    const p = new URLSearchParams(location.search);
    p.set("offset", String(n));
    return `/?${p}`;
  }
  return (
    <>
      <section className="hero-new">
        <div>
          <h1>
            Следующий вызов.
            <br />
            <em>Ваша команда.</em>
          </h1>
          <p>
            Находите внешние хакатоны, объединяйте навыки
            <br />и собирайте людей, с которыми хочется создавать.
          </p>
          <a className="primary-link" href="#catalog">
            Выбрать хакатон ↘
          </a>
        </div>
        <div className="hero-art" aria-hidden="true">
          <div className="orbit orbit-one" />
          <div className="orbit orbit-two" />
          <div className="team-visual">
            <div className="visual-caption">СОВПАЛИ ПО НАВЫКАМ</div>
            <div className="avatar-stack">
              <span>А</span>
              <span>М</span>
              <span>К</span>
              <span>+</span>
            </div>
            <strong>
              Идея обретает команду<span>Frontend · Backend · Дизайн</span>
            </strong>
            <div className="visual-progress">
              <i />
              <i />
              <i />
              <i />
            </div>
            <small>Разные навыки. Общая цель.</small>
          </div>
          <span className="floating-tag tag-code">&lt;/&gt; Создавать</span>
          <span className="floating-tag tag-design">✳ Пробовать новое</span>
        </div>
      </section>
      <section id="catalog">
        <div className="section-top">
          <h2>Открывайте возможности</h2>
          <div className="inline">
            <small>{value?.count ?? "…"} событий</small>
            <a className="secondary-link" href={createTeamHref(user)}>
              + Создать команду
            </a>
          </div>
        </div>
        <form className="catalog-filters" action="/">
          <label className="wide-filter">
            Название или описание
            <input
              name="q"
              placeholder="Название, тема, технология…"
              defaultValue={params.get("q") ?? ""}
            />
          </label>
          <label>
            Формат
            <select name="format" defaultValue={params.get("format") ?? ""}>
              <option value="">Все форматы</option>
              <option value="online">Онлайн</option>
              <option value="offline">Офлайн</option>
              <option value="hybrid">Гибрид</option>
            </select>
          </label>
          <label>
            Тема
            <select name="tag" defaultValue={params.get("tag") ?? ""}>
              <option value="">Все темы</option>
              {facets?.tags.map((t: Row) => (
                <option key={t.tag} value={t.tag}>
                  {t.tag} ({t.count})
                </option>
              ))}
            </select>
          </label>
          <Field
            name="from"
            label="Начало события — от (МСК)"
            type="date"
            value={params.get("from") ?? ""}
            required={false}
          />
          <Field
            name="to"
            label="Начало события — до (МСК)"
            type="date"
            value={params.get("to") ?? ""}
            required={false}
          />
          <label>
            Свежесть карточки
            <select
              name="freshness"
              defaultValue={params.get("freshness") ?? ""}
            >
              <option value="">Любая</option>
              <option value="fresh">Проверены за 48 часов</option>
              <option value="stale">Требуют обновления</option>
            </select>
          </label>
          <label className="checkbox filter-check">
            <input
              name="recruiting"
              type="checkbox"
              value="true"
              defaultChecked={params.get("recruiting") === "true"}
            />
            Есть команды со свободными местами
          </label>
          <div className="filter-actions">
            <button>Найти</button>
            <a href="/" className="reset-link">
              Сбросить фильтры
            </a>
          </div>
        </form>
        <p className="filter-note">
          При выборе периода события с неизвестной датой начала не показываются.
          Свежесть карточки не гарантирует наличие свободных мест у
          организатора.
        </p>
        <ErrorLine error={error} />
        {!value && !error && <p>Загружаем события…</p>}
        <div className="cards">
          {value?.events.map((e: Row) => (
            <a
              className="event-card"
              key={e.id}
              href={`/events/${encodeURIComponent(e.id)}`}
            >
              <div className="card-meta">
                <span>
                  {e.format === "online"
                    ? "Онлайн"
                    : e.format === "offline"
                      ? "Офлайн"
                      : e.format === "hybrid"
                        ? "Гибрид"
                        : "Формат уточняется"}
                </span>
                <span>↗</span>
              </div>
              <h3>{e.title}</h3>
              <p>
                {e.description?.slice(0, 150) ||
                  "Откройте событие, чтобы узнать подробности."}
              </p>
              <div className="tags">
                {e.tags?.slice(0, 3).map((t: string) => (
                  <span key={t}>{t}</span>
                ))}
              </div>
              <Freshness event={e} />
              {e.open_team_count > 0 && (
                <span className="recruiting-note">
                  Команд со свободными местами: {e.open_team_count}
                </span>
              )}
              <dl className="card-facts">
                <div>
                  <dt>Регистрация до</dt>
                  <dd>{date(e.registration_deadline_at)}</dd>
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
              <div className="card-bottom">
                <span>Начало · {eventDate(e)}</span>
                <small>Подробнее ↗</small>
              </div>
            </a>
          ))}
        </div>
        {value?.events.length === 0 && (
          <div className="empty">
            Подходящих событий пока нет. Измените поиск или дождитесь нового
            импорта.
          </div>
        )}
        <div className="pagination">
          {offset > 0 && <a href={page(Math.max(0, offset - 24))}>← Назад</a>}
          {value && offset + 24 < value.count && (
            <a href={page(offset + 24)}>Далее →</a>
          )}
        </div>
      </section>
    </>
  );
}
function Auth({ path, dict }: { path: string; dict: Row }) {
  const register = path === "/register";
  return (
    <Form
      title={register ? "Начнём знакомство" : "С возвращением"}
      button={register ? "Создать аккаунт" : "Войти"}
      submit={async (f) => {
        if (register && !f.getAll("skills").length)
          throw new Error("Добавьте хотя бы один навык");
        if (register && text(f, "password") !== text(f, "repeat"))
          throw new Error("Пароли не совпадают");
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
      <Field name="password" label="Пароль (от 10 символов)" type="password" />
      {register && (
        <>
          <Field name="repeat" label="Повтор пароля" type="password" />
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
function Profile({ dict }: { dict: Row }) {
  const { value: p, error } = useLoad("/me/profile");
  return (
    <>
      <h1>Ваш профиль</h1>
      <p className="lead">
        Покажите, что умеете и какой вклад хотите внести в команду.
      </p>
      <ErrorLine error={error} />
      {p && (
        <div className="two-columns">
          <Form
            title="О вас"
            submit={async (f) => {
              await api(
                "/me/profile",
                { ...data(f), skills: f.getAll("skills") },
                "PUT",
              );
              if (new URLSearchParams(location.search).has("next"))
                location.href = safeNext();
            }}
          >
            <Field name="name" label="Имя" value={p.name} />
            <Select
              name="skills"
              label="Навыки"
              options={dict.skills}
              value={p.skills}
              multiple
            />
            <Select
              name="role"
              label="Желаемая роль (необязательно)"
              options={["", ...dict.roles]}
              value={p.role}
            />
            <Area
              name="experience"
              label="Опыт (необязательно)"
              required={false}
              value={p.experience}
            />
            <Area
              name="description"
              label="О себе (необязательно)"
              value={p.description}
              required={false}
            />
            <Field
              name="contact"
              label="Контакт (необязательно, не публичный)"
              required={false}
              value={p.contact}
            />
          </Form>
          <div>
            <Form
              title="Аватар"
              submit={async (f) => {
                const file = f.get("avatar") as File;
                const response = await fetch("/api/me/avatar", {
                  method: "POST",
                  headers: { "X-CSRF-Token": csrf },
                  body: file,
                });
                if (!response.ok)
                  throw new Error((await response.json()).message);
              }}
            >
              {p.has_avatar ? (
                <img
                  className="avatar"
                  src={`/api/profiles/${p.id}/avatar`}
                  alt="Аватар"
                />
              ) : (
                <span className="avatar avatar-placeholder">
                  {p.name?.slice(0, 1)}
                </span>
              )}
              <label>
                PNG или JPEG, до 512 КБ
                <input
                  name="avatar"
                  type="file"
                  accept="image/png,image/jpeg"
                  required
                />
              </label>
            </Form>
            <p>
              <a href={`/profiles/${p.id}`}>Посмотреть публичный профиль ↗</a>
            </p>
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
          </div>
        </div>
      )}
    </>
  );
}
function PublicProfile({ id }: { id: string }) {
  const { value: p, error } = useLoad(`/profiles/${id}`);
  return (
    <>
      <ErrorLine error={error} />
      {p && (
        <article className="detail">
          {p.has_avatar && (
            <img
              className="avatar"
              src={`/api/profiles/${id}/avatar`}
              alt="Аватар"
            />
          )}
          <h1>{p.name}</h1>
          {p.role && <p className="lead">{p.role}</p>}
          <div className="tags">
            {p.skills?.map((s: string) => (
              <span key={s}>{s}</span>
            ))}
          </div>
          {p.experience && (
            <>
              <h2>Опыт</h2>
              <p>{p.experience}</p>
            </>
          )}
          {p.description && (
            <>
              <h2>О себе</h2>
              <p>{p.description}</p>
            </>
          )}
        </article>
      )}
    </>
  );
}
function EventPage({ id, user }: { id: string; user: Row | null }) {
  const { value: e, error } = useLoad(`/events/${encodeURIComponent(id)}`);
  const { value: teams } = useLoad(
    `/events/${encodeURIComponent(id)}/teams`,
    true,
  );
  return (
    <>
      <a href="/">← Все хакатоны</a>
      <ErrorLine error={error} />
      {e && (
        <>
          <article className="detail">
            <div className="eyebrow">
              Хакатон · {status(e.publication_status)}
            </div>
            <h1>{e.title}</h1>
            <div className="facts">
              <div>
                <small>Начало</small>
                {eventDate(e)}
              </div>
              <div>
                <small>Окончание</small>
                {date(e.end_at)}
              </div>
              <div>
                <small>Регистрация до</small>
                {date(e.registration_deadline_at)}
              </div>
              <div>
                <small>Призовой фонд</small>
                {e.prize_status === "none"
                  ? "Призовой фонд не предусмотрен"
                  : e.prize_pool || "Призовой фонд не указан"}
              </div>
              <div>
                <small>Организатор</small>
                {e.organizer &&
                !/^(nil+l?|null|none|n\/a|undefined|-)$/i.test(
                  e.organizer.trim(),
                )
                  ? e.organizer
                  : "Организатор уточняется"}
              </div>
            </div>
            <small>Время указано по Москве (МСК).</small>
            {e.description && <p className="preserve">{e.description}</p>}
            <div className="tags">
              {e.tags?.map((t: string) => (
                <span key={t}>{t}</span>
              ))}
            </div>
            <p>
              <a href={e.official_url} target="_blank" rel="noreferrer">
                Официальная страница ↗
              </a>
            </p>
            <Freshness event={e} />
          </article>
          <div className="section-top">
            <h2>Команды на событие</h2>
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
      <p className="lead">Команды, в которых вы создаёте результат вместе.</p>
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
  const [query, setQuery] = useState("");
  const id = useId();
  return (
    <div className="search-select">
      <label htmlFor={`${id}-search`}>
        {label} — поиск
        <input
          id={`${id}-search`}
          type="search"
          value={query}
          placeholder="Введите часть названия"
          onChange={(e) => setQuery(e.target.value)}
        />
      </label>
      <label htmlFor={id} className="sr-only">
        {label}
      </label>
      <select
        id={id}
        name={name}
        value={value}
        required
        onChange={(e) => onChange?.(e.target.value)}
      >
        <option value="">Выберите роль</option>
        {options
          .filter(
            (v) => v === value || v.toLowerCase().includes(query.toLowerCase()),
          )
          .map((v) => (
            <option key={v}>{v}</option>
          ))}
      </select>
    </div>
  );
}
function Openings({ dict, value = [] }: { dict: Row; value?: Row[] }) {
  const [seats, setSeats] = useState<Row[]>(() =>
    value
      .filter((v) => v.status !== "filled")
      .map((v) => ({ ...v, key: v.id })),
  );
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
          <div className="section-top">
            <strong>Вакансия {i + 1}</strong>
            {seat.status === "reserved" ? (
              <span className="badge offered">
                В резерве · условия сохранены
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
          {seat.status === "reserved" ? (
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
                Задачи (необязательно)
                <textarea
                  rows={2}
                  value={seat.tasks ?? ""}
                  onChange={(e) => update(seat.key, { tasks: e.target.value })}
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
      ))}
      <button
        className="secondary"
        type="button"
        onClick={() =>
          setSeats([
            ...seats,
            { key: crypto.randomUUID(), role: "", skills: [] },
          ])
        }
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
      label="Желаемые навыки (необязательно)"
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
function NewTeam({ dict }: { dict: Row }) {
  const [publish, setPublish] = useState(false);
  const event = new URLSearchParams(location.search).get("event") ?? "";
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
        button={publish ? "Опубликовать команду" : "Сохранить черновик"}
        submit={async (f) => {
          if (f.has("publish") && !text(f, "deadline"))
            throw new Error("Укажите срок набора");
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
            publish: f.has("publish"),
            team_allowed: f.has("team_allowed"),
          };
          const result = await api("/teams", payload);
          location.href = `/teams/${result.id}`;
        }}
      >
        {!event && <EventSelect />}
        <Field name="name" label="Название" required={publish} />
        <Area name="description" label="Идея и описание" required={publish} />
        <Area
          name="requirements"
          label="Что важно для участия"
          required={publish}
        />
        <Select
          name="captain_role"
          label="Ваша роль в составе"
          options={dict.roles}
        />
        <Field
          name="deadline"
          label="Набор до (ваше местное время)"
          type="datetime-local"
          value={localDate(new Date(Date.now() + 7 * 86400000).toISOString())}
          required={publish}
        />
        <Openings dict={dict} />
        <label className="checkbox">
          <input type="checkbox" name="team_allowed" required={publish} />Я
          проверил правила: командное участие разрешено, размер состава
          соответствует условиям
        </label>
        <label className="checkbox">
          <input
            type="checkbox"
            name="publish"
            checked={publish}
            onChange={(e) => setPublish(e.target.checked)}
          />
          Опубликовать сейчас (иначе сохранить черновик)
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
          <article className="detail">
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
            <h1>{t.name || "Черновик команды"}</h1>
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
            {captain && !showEdit && (
              <TeamApplications id={id} frozen={frozen} />
            )}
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
                          await api(`/teams/${id}/members/${m.id}/remove`, {});
                          await load();
                        }}
                      >
                        Исключить
                      </Button>
                      <Button
                        confirmMessage={"Передать капитанство этому участнику?"}
                        run={async () => {
                          await api(`/teams/${id}/transfer`, { user_id: m.id });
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
                        await api(`/teams/${id}/members/${m.id}/role`, data(f));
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
          </article>
          {t.events.map((ev: Row) => (
            <section className="event-part" key={ev.event_id}>
              <a href={`/events/${encodeURIComponent(ev.event_id)}`}>
                <h2>{ev.event_title}</h2>
              </a>
              {status(ev.status)}
              <p>Набор до {date(ev.deadline)}</p>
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
                    Свободных мест сейчас нет: они заняты или временно
                    зарезервированы.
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
              <div className="vacancies">
                {ev.vacancies
                  ?.filter((v: Row) => v.status !== "filled")
                  .map((v: Row) => (
                    <div className="vacancy" key={v.id}>
                      <div className="section-top">
                        <strong>{v.role}</strong>
                        <span
                          className={`badge ${v.status === "reserved" ? "offered" : "accepted"}`}
                        >
                          {frozen || ev.status !== "recruiting"
                            ? "Набор закрыт"
                            : v.status === "reserved"
                              ? "В резерве"
                              : "Открыта"}
                        </span>
                      </div>
                      {v.tasks && <p>{v.tasks}</p>}
                      {v.skills?.length > 0 && (
                        <div className="tags">
                          {v.skills.map((skill: string) => (
                            <span key={skill}>{skill}</span>
                          ))}
                        </div>
                      )}
                    </div>
                  ))}
              </div>
              {!member && ev.my_application && (
                <p className="notice">
                  Ваша заявка: {labels[ev.my_application.status]}.{" "}
                  <a href="/me/applications">Открыть мои заявки →</a>
                </p>
              )}
              {captain && showEdit && !frozen && ev.status === "recruiting" && (
                <>
                  <Form
                    title="Настройки набора"
                    submit={async (f) => {
                      await api(
                        `/teams/${id}/events/${encodeURIComponent(ev.event_id)}`,
                        {
                          deadline: new Date(text(f, "deadline")).toISOString(),
                          vacancies: vacancies(f),
                        },
                        "PATCH",
                      );
                      await load();
                    }}
                  >
                    <Field
                      name="deadline"
                      label="Новый срок"
                      type="datetime-local"
                      value={localDate(ev.deadline)}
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
              {!member &&
                !frozen &&
                !ev.my_application &&
                ev.status === "recruiting" &&
                new Date(ev.deadline).getTime() > Date.now() &&
                ev.openings.some((o: Row) => o.available > 0) && (
                  <Gate user={user}>
                    <Form
                      title="Хочу в команду"
                      button="Подать заявку"
                      submit={async (f) => {
                        await api(`/teams/${id}/applications`, {
                          event_id: ev.event_id,
                          roles: f.getAll("roles"),
                          message: text(f, "message"),
                        });
                        await load();
                      }}
                    >
                      <Select
                        name="roles"
                        label="Подходящие роли"
                        multiple
                        options={ev.openings
                          .filter((o: Row) => o.available > 0)
                          .map((o: Row) => o.role)}
                      />
                      <Area
                        name="message"
                        label="Почему хотите присоединиться?"
                      />
                    </Form>
                  </Gate>
                )}
            </section>
          ))}
          {captain && (
            <>
              {showEdit && (
                <>
                  <Form
                    title="Карточка команды"
                    submit={async (f) => {
                      await api(
                        `/teams/${id}`,
                        frozen
                          ? { description: text(f, "description") }
                          : { ...data(f), publish: f.has("publish") },
                        "PATCH",
                      );
                      await load();
                    }}
                  >
                    {!frozen && (
                      <Field name="name" label="Название" value={t.name} />
                    )}
                    <Area
                      name="description"
                      label="Описание"
                      value={t.description}
                    />
                    {!frozen && (
                      <Area
                        name="requirements"
                        label="Требования"
                        value={t.requirements}
                      />
                    )}
                    {t.status === "draft" && (
                      <label className="checkbox">
                        <input type="checkbox" name="publish" />
                        Опубликовать
                      </label>
                    )}
                  </Form>
                  {!frozen && (
                    <Form
                      title="Добавить или переназначить событие"
                      submit={async (f) => {
                        await api(`/teams/${id}/events`, {
                          event_id: text(f, "event_id"),
                          replace_event_id: text(f, "replace_event_id"),
                          deadline: new Date(text(f, "deadline")).toISOString(),
                          vacancies: vacancies(f),
                          team_allowed: f.has("team_allowed"),
                        });
                        await load();
                      }}
                    >
                      <EventSelect />
                      <label>
                        Что сделать
                        <select name="replace_event_id" defaultValue="">
                          <option value="">Добавить ещё одно событие</option>
                          {t.events
                            .filter((ev: Row) => ev.status === "recruiting")
                            .map((ev: Row) => (
                              <option key={ev.event_id} value={ev.event_id}>
                                Переназначить: {ev.event_title}
                              </option>
                            ))}
                        </select>
                      </label>
                      <Field
                        name="deadline"
                        label="Набор до"
                        type="datetime-local"
                      />
                      <Openings dict={dict} />
                      <label className="checkbox">
                        <input type="checkbox" name="team_allowed" required />
                        Правила допускают командное участие и этот размер
                        команды
                      </label>
                    </Form>
                  )}
                </>
              )}
              {showEdit && !frozen && (
                <Button
                  confirmMessage={
                    "Расформировать команду и закрыть все её наборы?"
                  }
                  danger
                  run={async () => {
                    await api(`/teams/${id}/cancel`, {});
                    location.reload();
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
function localDate(s: string) {
  const d = new Date(s);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}
function EventSelect() {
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
        <select key={search} name="event_id" required>
          <option value="">Выберите</option>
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
  return (
    <section>
      <div className="section-top">
        <h2>Заявки в команду</h2>
        <PendingCount
          count={value?.filter((a: Row) => a.status === "pending").length ?? 0}
        />
      </div>
      <ErrorLine error={error} />
      {value?.length === 0 && <p>Заявок пока нет.</p>}
      {value?.map((app: Row) => (
        <article className="application" key={app.id}>
          <div className="section-top">
            <a href={`/profiles/${app.user_id}`}>{app.profile.name}</a>
            {app.status === "offered" ? (
              <span className="badge offered">Ожидает ответа кандидата</span>
            ) : app.status === "accepted" ? (
              <span className="badge accepted">В составе команды</span>
            ) : (
              status(app.status)
            )}
          </div>
          <p>{app.message}</p>
          {app.profile.experience && <p>{app.profile.experience}</p>}
          <small>
            {app.roles.join(", ")} · {app.profile.skills?.join(", ")}
          </small>
          {app.reason && <p>{app.reason}</p>}
          {app.status === "pending" && !frozen && (
            <div className="inline">
              <Form
                button="Принять"
                submit={async (f) => {
                  const vacancyID = text(f, "vacancy_id");
                  const seat = app.vacancies?.find(
                    (v: Row) => v.id === vacancyID,
                  );
                  await api(`/applications/${app.id}/offer`, {
                    role: seat?.role,
                    vacancy_id: vacancyID,
                  });
                  await load();
                }}
              >
                <label>
                  Вакансия
                  <select name="vacancy_id" required>
                    <option value="">Выберите вакансию</option>
                    {app.vacancies
                      ?.filter(
                        (v: Row) =>
                          v.status === "available" &&
                          app.roles.includes(v.role),
                      )
                      .map((v: Row, index: number) => (
                        <option key={v.id} value={v.id}>
                          {v.role}
                          {v.tasks
                            ? ` · ${v.tasks.slice(0, 70)}`
                            : ` · место ${index + 1}`}
                        </option>
                      ))}
                  </select>
                </label>
                <small>
                  Место резервируется на 48 часов. Участник подтвердит
                  вступление.
                </small>
              </Form>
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
          )}
          {app.status === "offered" && (
            <p>
              Ожидаем согласия участника до {date(app.offered_until)}
              <br />
              <Countdown until={app.offered_until} />
            </p>
          )}
        </article>
      ))}
    </section>
  );
}
function Applications() {
  const { value, error, load } = useLoad("/me/applications", true);
  return (
    <>
      <h1>Ваш следующий шаг</h1>
      <p className="lead">Заявки и предложения от капитанов — в одном месте.</p>
      <ErrorLine error={error} />
      {value?.length === 0 && (
        <p className="empty">
          Вы ещё не подавали заявок. <a href="/">Найдите хакатон</a>.
        </p>
      )}
      {value?.map((app: Row) => (
        <article className="application" key={app.id}>
          <div className="section-top">
            <a href={`/teams/${app.team_id}`}>
              <h2>{app.team_name}</h2>
            </a>
            {status(app.status)}
          </div>
          <p>{app.message}</p>
          <small>{app.roles.join(", ")}</small>
          {app.reason && <p>{app.reason}</p>}
          {app.status === "offered" && (
            <>
              <p>
                Место зарезервировано до {date(app.offered_until)} ·{" "}
                {app.selected_role}
                <br />
                <Countdown until={app.offered_until} />
              </p>
              <Button
                run={async () => {
                  await api(`/applications/${app.id}/confirm`, {});
                  await load();
                }}
              >
                Подтвердить вступление
              </Button>
              <Button
                run={async () => {
                  await api(`/applications/${app.id}/decline`, {});
                  await load();
                }}
              >
                Отказаться
              </Button>
            </>
          )}
          {app.status === "pending" && (
            <>
              <Form
                title="Изменить заявку"
                submit={async (f) => {
                  await api(`/applications/${app.id}/edit`, {
                    roles: f.getAll("roles"),
                    message: text(f, "message"),
                  });
                  await load();
                }}
              >
                <Select
                  name="roles"
                  label="Роли"
                  options={app.available_roles ?? app.roles}
                  value={app.roles}
                  multiple
                />
                <Area name="message" label="Сообщение" value={app.message} />
              </Form>
              <Button
                run={async () => {
                  await api(`/applications/${app.id}/withdraw`, {});
                  await load();
                }}
              >
                Отозвать заявку
              </Button>
            </>
          )}
        </article>
      ))}
    </>
  );
}
function Admin() {
  const [tab, setTab] = useState("imports");
  return (
    <>
      <h1>Управление каталогом</h1>
      <div className="tabs">
        {[
          ["imports", "Импорт"],
          ["duplicates", "Похожие события"],
          ["events", "События"],
        ].map(([key, name]) => (
          <button
            className={tab === key ? "" : "secondary"}
            key={key}
            onClick={() => setTab(key)}
          >
            {name}
          </button>
        ))}
      </div>
      {tab === "imports" ? (
        <ImportAdmin />
      ) : tab === "duplicates" ? (
        <DuplicateAdmin />
      ) : (
        <EventAdmin />
      )}
    </>
  );
}
function ImportAdmin() {
  const cycles = useLoad("/admin/imports", true);
  const sources = useLoad("/admin/sources", true);
  const runs = useLoad("/admin/import-runs", true);
  const staged = useLoad("/admin/staged", true);
  return (
    <>
      <div className="section-top">
        <h2>Параллельный импорт</h2>
        <Button
          run={async () => {
            await api("/admin/imports", {});
            await cycles.load();
          }}
        >
          Начать полный цикл
        </Button>
      </div>
      <p>
        Новые результаты до завершения цикла и проверки дублей видны только
        здесь. Лента продолжает показывать опубликованные версии.
      </p>
      <ErrorLine error={cycles.error} />
      <div className="cards">
        {sources.value?.map((s: Row) => (
          <article className="event-card" key={s.id}>
            <h3>{s.name}</h3>
            {s.enabled === false ? (
              <span className="badge">Отключён</span>
            ) : (
              status(s.status)
            )}
            {s.disabled_reason && <p>{s.disabled_reason}</p>}
            <p>Последний успех: {date(s.last_success_at)}</p>
            {s.last_error && <p className="error">{s.last_error}</p>}
            {s.enabled !== false && (
              <Button run={() => api("/admin/imports", { source: s.id })}>
                Обновить источник
              </Button>
            )}
          </article>
        ))}
      </div>
      <h2>Циклы</h2>
      {cycles.value?.map((c: Row) => (
        <p key={c.id}>
          {status(c.status)} {date(c.created_at)} ·{" "}
          {c.requested_source || "Все источники"}
        </p>
      ))}
      <h2>Запуски источников</h2>
      {runs.value?.map((r: Row) => (
        <details key={r.id}>
          <summary>
            {sources.value?.find((s: Row) => s.id === r.source_id)?.name ||
              r.source_id}{" "}
            · {labels[r.status]} ·{" "}
            {date(r.data?.result?.finished_at ?? r.data?.finished_at)}
            {` · принято ${r.data?.result?.valid_count ?? r.data?.valid_count ?? 0}, отклонено ${r.data?.result?.rejected?.length ?? r.data?.rejected_count ?? 0}`}
            {(r.data?.error || r.data?.error_summary) &&
              ` · ${r.data.error || r.data.error_summary}`}
            {!r.complete && " · полный обход не подтверждён"}
          </summary>
          <p>
            Технический ID: <code>{r.id}</code>
          </p>
          <pre>{JSON.stringify(r.data, null, 2)}</pre>
        </details>
      ))}
      <h2>Промежуточные события</h2>
      <p>{staged.value?.length ?? 0} карточек (последние 1000)</p>
      <div className="cards">
        {staged.value?.map((e: Row) => (
          <article className="event-card" key={`${e.cycle_id}:${e.id}`}>
            <small>{e.source_name}</small>
            <h3>{e.title}</h3>
            <p>{eventDate(e)}</p>
            <a href={e.official_url} target="_blank" rel="noreferrer">
              Первоисточник ↗
            </a>
          </article>
        ))}
      </div>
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

function EventAdmin() {
  const [scope, setScope] = useState("catalog");
  const { value, error, load } = useLoad(`/admin/events?scope=${scope}`);
  const [edit, setEdit] = useState<Row | null>(null);
  const base = edit ?? {};
  return (
    <>
      <h2>События</h2>
      <div className="tabs" aria-label="Область событий">
        <button
          type="button"
          className={scope === "catalog" ? "" : "secondary"}
          aria-pressed={scope === "catalog"}
          onClick={() => {
            setScope("catalog");
            setEdit(null);
          }}
        >
          Каталог
        </button>
        <button
          type="button"
          className={scope === "test" ? "" : "secondary"}
          aria-pressed={scope === "test"}
          onClick={() => {
            setScope("test");
            setEdit(null);
          }}
        >
          Лаборатория
        </button>
      </div>
      {scope === "test" && (
        <p className="notice">
          Тестовые объявления видны только администраторам. Они сохранены для
          проверки карточек и не появляются в общей ленте, поиске и списке
          команд.
        </p>
      )}
      <Button run={async () => setEdit({ is_test: scope === "test" })}>
        {scope === "test" ? "+ Тестовое объявление" : "Добавить вручную"}
      </Button>
      <ErrorLine error={error} />
      {edit && (
        <Form
          key={base.id ?? "new"}
          title={base.id ? "Редактировать событие" : "Новое событие"}
          submit={async (f) => {
            const fields: Row = {
              title: text(f, "title"),
              description: text(f, "description"),
              organizer: text(f, "organizer"),
              prize_pool: text(f, "prize_pool"),
              prize_status: text(f, "prize_status"),
              official_url: text(f, "official_url"),
              source_url: text(f, "source_url"),
              start_precision: text(f, "start_precision"),
              format: text(f, "format"),
              is_test: Boolean(base.is_test),
            };
            for (const key of [
              "start_at",
              "end_at",
              "registration_deadline_at",
            ])
              fields[key] = text(f, key)
                ? new Date(text(f, key)).toISOString()
                : null;
            fields.image_url = text(f, "image_url");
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
            else {
              const created = await api("/admin/events", fields);
              setScope(created.is_test ? "test" : "catalog");
            }
            setEdit(null);
            await load();
          }}
        >
          {base.is_test && (
            <p className="notice">
              Лаборатория · доступно только администраторам
            </p>
          )}
          {!edit?.id && scope !== "test" && (
            <label className="checkbox">
              <input
                type="checkbox"
                checked={Boolean(base.is_test)}
                onChange={(e) =>
                  setEdit({ ...base, is_test: e.target.checked })
                }
              />
              Тестовое объявление — только для администратора
            </label>
          )}
          <Field name="title" label="Название" value={base.title} />
          <Area name="description" label="Описание" value={base.description} />
          <Field
            name="organizer"
            label="Организатор"
            value={base.organizer}
            required={false}
          />
          <Field
            name="prize_pool"
            label="Призовой фонд (сумма и валюта или описание)"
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
          <Field
            name="official_url"
            label="Официальная ссылка"
            value={base.official_url}
            type="url"
          />
          <Field
            name="source_url"
            label="Источник"
            value={base.source_url}
            required={false}
            type="url"
          />
          {["start_at", "end_at", "registration_deadline_at"].map((key, i) => (
            <Field
              key={key}
              name={key}
              label={["Начало", "Окончание", "Регистрация до"][i]}
              type="datetime-local"
              value={base[key] ? localDate(base[key]) : ""}
              required={false}
            />
          ))}
          <Select
            name="start_precision"
            label="Точность начала"
            options={["date", "datetime", "month"]}
            value={base.start_precision ?? "date"}
          />
          <Select
            name="format"
            label="Формат"
            options={["online", "offline", "hybrid"]}
            value={base.format ?? "online"}
          />
          {base.id && !base.is_test && (
            <Select
              name="status"
              label="Публикация"
              options={["published", "hidden", "archived"]}
              value={base.publication_status}
            />
          )}
        </Form>
      )}
      {value &&
        !value.some((e: Row) =>
          scope === "test" ? e.is_test : !e.is_test,
        ) && (
          <p className="empty">
            {scope === "test"
              ? "Тестовых объявлений пока нет. Создайте первое для проверки карточек."
              : "Событий пока нет."}
          </p>
        )}
      <div className="cards">
        {value
          ?.filter((e: Row) => (scope === "test" ? e.is_test : !e.is_test))
          .map((e: Row) => (
            <article className="event-card" key={e.id}>
              {e.is_test ? (
                <span className="badge">
                  Лаборатория · только администратор
                </span>
              ) : (
                status(e.publication_status)
              )}
              <h3>{e.title}</h3>
              <p>{eventDate(e)}</p>
              <small>{e.source_name || "Добавлено вручную"}</small>
              <Button run={async () => setEdit(e)}>Редактировать</Button>
            </article>
          ))}
      </div>
    </>
  );
}
