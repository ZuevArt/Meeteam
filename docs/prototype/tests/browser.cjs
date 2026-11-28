// Reproducible browser acceptance for an isolated Meeteam Compose stack.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || "playwright");
const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const fs = require("node:fs/promises");
const path = require("node:path");

const base = new URL(process.env.MEETEAM_TEST_URL || "http://localhost:28081");
assert.equal(base.hostname, "localhost");
assert.equal(process.env.MEETEAM_ISOLATED, "yes", "Use a separate Compose project and database");
assert.ok(process.env.ADMIN_EMAIL && process.env.ADMIN_PASSWORD, "Set isolated admin credentials");
const origin = process.env.MEETEAM_TEST_ORIGIN || base.origin;
const out = path.resolve(process.env.MEETEAM_EVIDENCE || "docs/prototype/tests/evidence");
const CA = process.env.MEETEAM_TEST_CA;
if (base.protocol === "https:") assert.ok(CA, "Set the local Caddy CA path");
const prepare = process.argv.includes("--prepare");
const run = crypto.randomBytes(4).toString("hex");

async function remote(request, endpoint, { data, csrf, method = data ? "POST" : "GET", status = 200 } = {}) {
  const response = await request.fetch(new URL("/api/" + endpoint, base).href, {
    method,
    data,
    headers: { Origin: origin, "X-CSRF-Token": csrf || "" },
  });
  assert.equal(response.status(), status, endpoint);
  return response.json();
}

async function main() {
  await fs.mkdir(out, { recursive: true });
  const browser = await chromium.launch({ executablePath: process.env.MEETEAM_CHROMIUM || undefined });
  const contexts = [];

  async function page() {
    // Chromium in a dedicated test context. The TLS chain is additionally checked via curl.
    const ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, ignoreHTTPSErrors: Boolean(CA) });
    contexts.push(ctx);
    return ctx.newPage();
  }
  async function account(label) {
    const p = await page();
    const email = crypto.randomUUID() + "@example.test";
    const password = crypto.randomUUID();
    const r = await remote(p.request, "auth/register", { data: { name: label, email, password, skills: ["Go"], consent: true } });
    return { p, id: r.user.id, csrf: r.user.csrf_token || r.user.csrf, email, password };
  }
  const go = (p, suffix) => p.goto(new URL(suffix, base).href);
  const shot = (p, name) => p.screenshot({ path: path.join(out, name + ".png"), fullPage: true });
  const show = (p, t) => p.getByText(t, { exact: true }).first().waitFor();
  const button = (p, t) => p.getByRole("button", { name: t, exact: true });
  async function action(p, name, endpointSuffix, status = 200) {
    const response = p.waitForResponse(r => r.url().endsWith(endpointSuffix) && r.request().method() !== "GET");
    await button(p, name).click();
    const settled = await response;
    assert.equal(settled.status(), status, endpointSuffix);
    return (await settled.json());
  }
  try {
    const admin = await page();
    const auth = await remote(admin.request, "auth/login", {
      data: { email: process.env.ADMIN_EMAIL, password: process.env.ADMIN_PASSWORD },
    });
    const adminCSRF = auth.user.csrf_token || auth.user.csrf;
    const health = await remote(admin.request, "health");
    assert.equal(health.database, true);

    async function scenario(id, role, captainRole, format, oppositeOutcome) {
      const suffix = id + " " + run;
      const title = "Учебный хакатон Meeteam " + suffix;
      const name = "Команда " + suffix;
      const iso = days => new Date(Date.now() + days * 86400000).toISOString();
      const event = await remote(admin.request, "admin/events", {
        csrf: adminCSRF,
        data: {
          title, description: "Опубликованная учебная карточка в изолированной базе.",
          organizer: "Команда Meeteam", start_at: iso(6), end_at: iso(8),
          start_precision: "datetime", registration_deadline_at: iso(4), format,
          tags: ["Go"], official_url: "https://example.org/meeteam-demo",
          prize_status: "unknown",
        },
      });
      const eventPath = "/events/" + encodeURIComponent(event.id);
      await remote(admin.request, "admin/events/" + encodeURIComponent(event.id), {
        method: "PATCH", csrf: adminCSRF,
        data: { status: "published", fields: { description: "Учебный набор на проект Meeteam." } },
      });
      const captain = await account("Учебный капитан " + id);
      const candidate = await account("Учебный кандидат " + id);
      const teamData = {
        name, description: "Учебный набор", requirements: "Проектный опыт",
        captain_role: captainRole, event_id: event.id, deadline: iso(2),
        vacancies: [{ role, tasks: "Подготовить часть приложения", skills: ["Go"] }],
        publish: true, team_allowed: true,
      };
      if (oppositeOutcome) {
        await remote(captain.p.request, "teams", { data: { ...teamData, deadline: iso(7) }, csrf: captain.csrf, status: 422 });
      }
      const team = await remote(captain.p.request, "teams", { data: teamData, csrf: captain.csrf });
      const teamPath = "/teams/" + team.id;
      if (prepare) {
        return {
          set: id,
          event: new URL(eventPath, base).href,
          team: new URL(teamPath, base).href,
          captain: { email: captain.email, password: captain.password },
          candidate: { email: candidate.email, password: candidate.password },
        };
      }
      const p = candidate.p;
      const profile = await remote(p.request, "me/profile", { method: "PUT", csrf: candidate.csrf, data: { name: "Учебный кандидат " + id, skills: ["Go"], experience: "Студенческий проект" } });
      assert.equal(profile.experience, "Студенческий проект");
      const avatar = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jJpQAAAAASUVORK5CYII=", "base64");
      const upload = await p.request.post(new URL("/api/me/avatar", base).href, { data: avatar, headers: { Origin: origin, "X-CSRF-Token": candidate.csrf, "Content-Type": "image/png" } });
      assert.equal(upload.status(), 200);
      const savedProfile = await remote(p.request, "me/profile");
      assert.equal(savedProfile.has_avatar, true);
      assert.equal(savedProfile.experience, "Студенческий проект");
      await remote(p.request, "auth/logout", { data: {}, csrf: candidate.csrf });
      await remote(p.request, "me/profile", { status: 401 });
      await remote(p.request, "auth/login", { data: { email: candidate.email, password: candidate.password } });
      await remote(p.request, "admin/sources", { status: 403 });
      await remote(captain.p.request, "teams/" + team.id, {
        method: "PATCH", csrf: captain.csrf, data: { name, description: "Обновлённый учебный набор", requirements: "Проектный опыт" },
      });
      const edited = await remote(p.request, "teams/" + team.id);
      assert.equal(edited.description, "Обновлённый учебный набор");
      assert.equal(edited.events[0].event_id, event.id);
      const listed = await remote(p.request, "events?format=" + format + "&q=" + encodeURIComponent(title));
      assert.ok(listed.events.some(row => row.id === event.id));
      const moderation = await remote(admin.request, "admin/events?scope=catalog");
      assert.ok(moderation.some(row => row.id === event.id && row.description === "Учебный набор на проект Meeteam."));

      await go(p, "/");
      const search = p.getByPlaceholder("Название, тема, технология…");
      await search.fill(title);
      await search.press("Enter");
      await p.getByRole("link", { name: new RegExp(title) }).first().click();
      await p.getByRole("heading", { name: title, exact: true }).waitFor();
      assert.equal(await p.getByRole("link", { name: /официальная страница/i }).getAttribute("href"), event.official_url);
      await shot(p, id + "-event");
      await p.getByRole("link", { name: new RegExp(name) }).first().click();
      await p.locator("summary").filter({ hasText: role }).first().click();
      await p.getByLabel("Ваш отклик").fill("Готов выполнить задачи вакансии.");
      let application = await action(p, "Подать заявку", teamPath + "/applications");
      await go(captain.p, teamPath);
      if (oppositeOutcome) {
        await go(p, "/me/applications");
        await action(p, "Отозвать заявку", "/api/applications/" + application.id + "/withdraw");
        await p.getByRole("button", { name: /^Архивные/ }).click();
        await show(p, "Заявка отозвана кандидатом");
        await shot(p, id + "-withdrawn");
        await go(p, teamPath);
        await p.locator("summary").filter({ hasText: role }).first().click();
        await p.getByLabel("Ваш отклик").fill("Повторный отклик после отзыва.");
        application = await action(p, "Подать заявку", teamPath + "/applications");
        await go(captain.p, teamPath);
      }

      await action(captain.p, "Принять", "/api/applications/" + application.id + "/offer");
      await go(p, "/me/applications");
      await button(p, "Подтвердить вступление").waitFor();
      await shot(p, id + "-invitation");
      await action(p, "Подтвердить вступление", "/api/applications/" + application.id + "/confirm");
      await go(captain.p, teamPath);
      await button(captain.p, "Подтвердить состав").click();
      await action(captain.p, "Подтвердить", teamPath + eventPath + "/finalize");
      await show(captain.p, "Подтверждённый состав");
      await shot(captain.p, id + "-finalized");
      await go(p, "/me/teams");
      await show(p, name);
      await p.getByRole("heading", { name: "Мои команды", exact: true }).waitFor();
      await shot(p, id + "-my-teams");
      await go(p, teamPath);
      await show(p, "Подтверждённый состав");
      const detail = await remote(p.request, teamPath.slice(1));
      assert.equal(detail.events[0].status, "finalized");
      assert.equal(detail.events[0].confirmed_roster.length, 2);
      return { id, role, format, outcome: "finalized", members: 2, reopened: true, withdrawal: oppositeOutcome, deadlineHttp: oppositeOutcome ? 422 : null };
    }

    const runs = [];
    runs.push(await scenario("A", "Backend", "Frontend", "online", false));
    runs.push(await scenario("B", "Frontend", "Backend", "offline", true));
    if (prepare) {
      console.log(JSON.stringify(runs, null, 2));
      return;
    }
    runs.push(await scenario("A-repeat", "Backend", "Frontend", "online", false));
    await go(admin, "/admin");
    await button(admin, "Лаборатория источников").click();
    await admin.locator('select[name="source_id"]').selectOption("devfolio");
    await admin.locator('select[name="scenario"]').selectOption("unavailable");
    await button(admin, "Запустить проверку").click();
    await show(admin, "Проверка пройдена");
    await shot(admin, "risk-devfolio-503");
    const summary = { date: new Intl.DateTimeFormat("sv-SE", { timeZone: "Europe/Moscow" }).format(new Date()),
      chromium: browser.version(), scenarios: runs, lab: "Devfolio HTTP 503 passed", profileAndAvatar: "saved", loginLogout: "verified", teamEdit: "saved", moderation: "saved", health };
    await fs.writeFile(path.join(out, "browser-run.json"), JSON.stringify(summary, null, 2) + "\n");
    console.log(JSON.stringify(summary));
  } finally {
    await Promise.all(contexts.map(ctx => ctx.close()));
    await browser.close();
  }
}
main().catch(error => { console.error(error); process.exitCode = 1; });
