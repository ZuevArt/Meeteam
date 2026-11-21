import {
  useEffect,
  useState,
  useId,
  type FormEvent,
  type ReactNode,
} from "react";
import "./prototype.css";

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
    ? new Date(v).toLocaleString("ru-RU", { timeZone: "Europe/Moscow" })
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
  if (multiple) {
    const selected = Array.isArray(value) ? value : [];
    return (
      <fieldset className="choice-grid">
        <legend>{label}</legend>
        <div>
          {options.map((v) => (
            <label className="choice" key={v}>
              <input
                type="checkbox"
                name={name}
                value={v}
                defaultChecked={selected.includes(v)}
              />
              {v}
            </label>
          ))}
        </div>
        <small>Отметьте один или несколько вариантов.</small>
      </fieldset>
    );
  }
  return (
    <label htmlFor={id}>
      {label}
      <select id={id} name={name} defaultValue={value} required>
        {!value && <option value="">Выберите</option>}
        {options.map((v) => (
          <option key={v}>{v}</option>
        ))}
      </select>
    </label>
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
      <header className="site-header">
        <a className="logo" href="/">
          mee<span>team</span>
          <i>●</i>
        </a>
        <nav>
          <a href="/">Хакатоны</a>
          {user && (
            <>
              <a href="/me/teams">Мои команды</a>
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
      <main>
        {!ready ? (
          <p>Загружаем…</p>
        ) : (
          <>
            <div className="eyebrow">ЛЮДИ · ИДЕИ · ХАКАТОНЫ</div>
            {path === "/" ? (
              <Catalog />
            ) : path === "/login" || path === "/register" ? (
              <Auth path={path} />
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
              <Gate user={user}>
                <NewTeam dict={dict} />
              </Gate>
            ) : path.startsWith("/events/") ? (
              <EventPage id={decodeURIComponent(path.split("/")[2])} />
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
  children,
}: {
  user: Row | null;
  admin?: boolean;
  children: ReactNode;
}) {
  return !user ? (
    <p>
      Для продолжения{" "}
      <a
        href={`/login?next=${encodeURIComponent(location.pathname + location.search)}`}
      >
        войдите в аккаунт
      </a>
      .
    </p>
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
function Catalog() {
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
          <span>идея</span>
          <b>+</b>
          <span>люди</span>
          <strong>→ результат</strong>
        </div>
      </section>
      <section id="catalog">
        <div className="section-top">
          <h2>Открывайте возможности</h2>
          <small>{value?.count ?? "…"} событий</small>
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
                {e.tags
                  ?.slice(0, 3)
                  .map((t: string) => <span key={t}>{t}</span>)}
              </div>
              <Freshness event={e} />
              {e.open_team_count > 0 && (
                <span className="recruiting-note">
                  Команд со свободными местами: {e.open_team_count}
                </span>
              )}
              <div className="card-bottom">
                <span>{eventDate(e)}</span>
                <small>{e.source_name}</small>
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
function Auth({ path }: { path: string }) {
  const safeNext = () => {
    const next =
      new URLSearchParams(location.search).get("next") ?? "/me/profile";
    return next.startsWith("/") && !next.startsWith("//")
      ? next
      : "/me/profile";
  };
  const register = path === "/register";
  return (
    <Form
      title={register ? "Начнём знакомство" : "С возвращением"}
      button={register ? "Создать аккаунт" : "Войти"}
      submit={async (f) => {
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
              }
            : data(f),
        );
        location.href = safeNext();
      }}
    >
      {register && <Field name="name" label="Как вас зовут?" />}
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
        <a href={register ? "/login" : `/register${location.search}`}>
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
            submit={(f) =>
              api(
                "/me/profile",
                { ...data(f), skills: f.getAll("skills") },
                "PUT",
              )
            }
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
              label="Желаемая роль"
              options={dict.roles}
              value={p.role}
            />
            <Area
              name="experience"
              label="Опыт — можно написать «начинающий»"
              value={p.experience}
            />
            <Area name="description" label="О себе" value={p.description} />
            <Field
              name="contact"
              label="Telegram или другой контакт (не публичный)"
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
          <p className="lead">{p.role}</p>
          <div className="tags">
            {p.skills?.map((s: string) => <span key={s}>{s}</span>)}
          </div>
          <h2>Опыт</h2>
          <p>{p.experience}</p>
          <h2>О себе</h2>
          <p>{p.description}</p>
        </article>
      )}
    </>
  );
}
function EventPage({ id }: { id: string }) {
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
              {e.source_name} · {status(e.publication_status)}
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
                <small>Организатор</small>
                {e.organizer || "Уточняется"}
              </div>
            </div>
            <p className="preserve">{e.description}</p>
            <div className="tags">
              {e.tags?.map((t: string) => <span key={t}>{t}</span>)}
            </div>
            <p>
              <a href={e.official_url} target="_blank" rel="noreferrer">
                Официальная страница ↗
              </a>{" "}
              ·{" "}
              <a href={e.source_url} target="_blank" rel="noreferrer">
                Источник ↗
              </a>
            </p>
            <Freshness event={e} />
          </article>
          <div className="section-top">
            <h2>Команды на событие</h2>
            {e.publication_status === "published" && (
              <a
                className="primary-link"
                href={`/teams/new?event=${encodeURIComponent(id)}`}
              >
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
      <h1>Мои команды</h1>
      <p className="lead">Команды, в которых вы создаёте результат вместе.</p>
      <ErrorLine error={error} />
      <div className="cards">
        {value?.map((t: Row) => (
          <a className="event-card" key={t.id} href={`/teams/${t.id}`}>
            {status(t.status)}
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
function Openings({ dict, value }: { dict: Row; value?: Row[] }) {
  return (
    <fieldset>
      <legend>Места по ролям</legend>
      <small>
        Общее число мест каждой роли, включая капитана и текущий состав. 0 —
        роль не нужна.
      </small>
      {dict.roles.map((role: string) => (
        <label className="role-line" key={role}>
          {role}
          <input
            name={`places:${role}`}
            type="number"
            min="0"
            max="100"
            defaultValue={value?.find((v) => v.role === role)?.places ?? 0}
          />
        </label>
      ))}
    </fieldset>
  );
}
function openings(f: FormData, dict: Row) {
  return dict.roles
    .map((role: string) => ({
      role,
      places: Number(f.get(`places:${role}`) ?? 0),
    }))
    .filter((v: Row) => v.places > 0);
}
function NewTeam({ dict }: { dict: Row }) {
  const event = new URLSearchParams(location.search).get("event") ?? "";
  return (
    <>
      <h1>Соберите свою команду</h1>
      <Form
        button="Сохранить команду"
        submit={async (f) => {
          if (f.has("publish") && !text(f, "deadline"))
            throw new Error("Укажите срок набора");
          const payload = {
            name: text(f, "name"),
            description: text(f, "description"),
            requirements: text(f, "requirements"),
            captain_role: text(f, "captain_role"),
            event_id: event,
            deadline: text(f, "deadline")
              ? new Date(text(f, "deadline")).toISOString()
              : new Date(Date.now() + 7 * 86400000).toISOString(),
            openings: openings(f, dict),
            publish: f.has("publish"),
            team_allowed: f.has("team_allowed"),
          };
          const result = await api("/teams", payload);
          location.href = `/teams/${result.id}`;
        }}
      >
        <Field name="name" label="Название" required={false} />
        <Area name="description" label="Идея и описание" required={false} />
        <Area
          name="requirements"
          label="Что важно для участия"
          required={false}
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
          required={false}
        />
        <Openings dict={dict} />
        <label className="checkbox">
          <input type="checkbox" name="team_allowed" />Я проверил правила:
          командное участие разрешено, размер состава соответствует условиям
        </label>
        <label className="checkbox">
          <input type="checkbox" name="publish" />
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
  const [showEdit, setShowEdit] = useState(false);
  return (
    <>
      <ErrorLine error={error} />
      {t && (
        <>
          <article className="detail">
            {status(t.status)}
            <h1>{t.name || "Черновик команды"}</h1>
            <p className="lead preserve">{t.description}</p>
            <h2>Что важно для участия</h2>
            <p className="preserve">{t.requirements}</p>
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
                  {m.contact && (
                    <span className="contact">Связаться: {m.contact}</span>
                  )}
                  {captain && m.id !== user?.id && (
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
                  {captain && (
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
            {member && !captain && (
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
                {ev.openings.map((o: Row) => (
                  <div className="vacancy" key={o.role}>
                    <strong>{o.role}</strong>
                    <span>
                      {o.occupied} в составе · {o.reserved} в резерве
                    </span>
                    <b>
                      {ev.status === "recruiting"
                        ? `${o.available} свободно`
                        : "Набор закрыт"}
                    </b>
                    <small>Всего мест: {o.places}</small>
                  </div>
                ))}
              </div>
              {!member && ev.my_application && (
                <p className="notice">
                  Ваша заявка: {labels[ev.my_application.status]}.{" "}
                  <a href="/me/applications">Открыть мои заявки →</a>
                </p>
              )}
              {captain && ev.status === "recruiting" && (
                <>
                  <Form
                    title="Настройки набора"
                    submit={async (f) => {
                      await api(
                        `/teams/${id}/events/${encodeURIComponent(ev.event_id)}`,
                        {
                          deadline: new Date(text(f, "deadline")).toISOString(),
                          openings: openings(f, dict),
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
                    <Openings dict={dict} value={ev.openings} />
                  </Form>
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
              <Button run={async () => setShowEdit(!showEdit)}>
                Редактировать команду / события
              </Button>
              {showEdit && (
                <>
                  <Form
                    title="Карточка команды"
                    submit={async (f) => {
                      await api(
                        `/teams/${id}`,
                        { ...data(f), publish: f.has("publish") },
                        "PATCH",
                      );
                      await load();
                    }}
                  >
                    <Field name="name" label="Название" value={t.name} />
                    <Area
                      name="description"
                      label="Описание"
                      value={t.description}
                    />
                    <Area
                      name="requirements"
                      label="Требования"
                      value={t.requirements}
                    />
                    {t.status === "draft" && (
                      <label className="checkbox">
                        <input type="checkbox" name="publish" />
                        Опубликовать
                      </label>
                    )}
                  </Form>
                  <Form
                    title="Добавить или переназначить событие"
                    submit={async (f) => {
                      await api(`/teams/${id}/events`, {
                        event_id: text(f, "event_id"),
                        replace_event_id: text(f, "replace_event_id"),
                        deadline: new Date(text(f, "deadline")).toISOString(),
                        openings: openings(f, dict),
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
                      Правила допускают командное участие и этот размер команды
                    </label>
                  </Form>
                </>
              )}
              <TeamApplications id={id} />
              <Button
                confirmMessage={"Отменить команду и все её наборы?"}
                danger
                run={async () => {
                  await api(`/teams/${id}/cancel`, {});
                  location.reload();
                }}
              >
                Отменить команду
              </Button>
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

function TeamApplications({ id }: { id: string }) {
  const { value, error, load } = useLoad(`/teams/${id}/applications`, true);
  return (
    <section>
      <h2>Кандидаты</h2>
      <ErrorLine error={error} />
      {value?.length === 0 && <p>Заявок пока нет.</p>}
      {value?.map((app: Row) => (
        <article className="application" key={app.id}>
          <div className="section-top">
            <a href={`/profiles/${app.user_id}`}>{app.profile.name}</a>
            {app.status === "offered" ? (
              <span className="badge offered">Ожидает ответа кандидата</span>
            ) : (
              status(app.status)
            )}
          </div>
          <p>{app.message}</p>
          <p>{app.profile.experience}</p>
          <small>
            {app.roles.join(", ")} · {app.profile.skills?.join(", ")}
          </small>
          {app.reason && <p>{app.reason}</p>}
          {app.status === "pending" && (
            <div className="inline">
              <Form
                button="Предложить место на 48 часов"
                submit={async (f) => {
                  await api(`/applications/${app.id}/offer`, data(f));
                  await load();
                }}
              >
                <Select name="role" label="Роль" options={app.roles} />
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
              Ожидаем подтверждения до {date(app.offered_until)}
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
            {status(s.status)}
            <p>Последний успех: {date(s.last_success_at)}</p>
            {s.last_error && <p className="error">{s.last_error}</p>}
            <Button run={() => api("/admin/imports", { source: s.id })}>
              Обновить источник
            </Button>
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
            {r.source_id} · {labels[r.status]} · полный обход:{" "}
            {r.complete ? "да" : "не доказан"}
          </summary>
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
                    {e.tags?.map((tag: string) => <span key={tag}>{tag}</span>)}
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
  const { value, error, load } = useLoad("/admin/events");
  const [edit, setEdit] = useState<Row | null>(null);
  const base = edit ?? {};
  return (
    <>
      <h2>События</h2>
      <Button run={async () => setEdit({})}>Добавить вручную</Button>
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
              official_url: text(f, "official_url"),
              source_url: text(f, "source_url"),
              start_precision: text(f, "start_precision"),
              format: text(f, "format"),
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
                { fields, status: text(f, "status") },
                "PATCH",
              );
            else await api("/admin/events", fields);
            setEdit(null);
            await load();
          }}
        >
          <Field name="title" label="Название" value={base.title} />
          <Area name="description" label="Описание" value={base.description} />
          <Field
            name="organizer"
            label="Организатор"
            value={base.organizer}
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
          {base.id && (
            <Select
              name="status"
              label="Публикация"
              options={["published", "hidden", "archived"]}
              value={base.publication_status}
            />
          )}
        </Form>
      )}
      <div className="cards">
        {value?.map((e: Row) => (
          <article className="event-card" key={e.id}>
            {status(e.publication_status)}
            <h3>{e.title}</h3>
            <p>{eventDate(e)}</p>
            <Button run={async () => setEdit(e)}>Редактировать</Button>
          </article>
        ))}
      </div>
    </>
  );
}
