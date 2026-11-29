# Репетиция и воспроизведение проверок

Приложение проверено на образе из чистого `8741b23`. Здесь хранятся тесты и доказательства защиты. Модульные и интеграционные тесты Go запускаются из исходного дерева.

## Изолированный локальный стенд

В PowerShell из рабочего репозитория с папкой `docs/prototype` выполните команды. Если уже подготовлена чистая копия кода, используйте её абсолютный путь в `$src`.

```powershell
$repo = (Get-Location).Path
$src = Join-Path $repo 'artifacts/prototype-8741b23'
if (Test-Path -LiteralPath $src) { throw 'Для первого запуска укажите пустую папку или используйте готовый checkout.' }
New-Item -ItemType Directory -Force $src | Out-Null
$archive = Join-Path $repo 'artifacts/prototype-8741b23.zip'
git archive --format=zip --output=$archive 8741b23
if ($LASTEXITCODE) { throw 'Не удалось получить код 8741b23' }
Expand-Archive -LiteralPath $archive -DestinationPath $src
$adminPassword = [guid]::NewGuid().ToString('N')
$dbPassword = [guid]::NewGuid().ToString('N')
$settings = @(
  'POSTGRES_USER=meeteam'
  'POSTGRES_DB=meeteam'
  "POSTGRES_PASSWORD=$dbPassword"
  'APP_ORIGIN=http://localhost:28081'
  'ADMIN_EMAIL=admin@meeteam.local'
  "ADMIN_PASSWORD=$adminPassword"
)
$settings | Set-Content -Encoding ascii -LiteralPath (Join-Path $src '.env')
$overlay = Join-Path $repo 'docs/prototype/tests/compose.rehearsal.yaml'
docker compose --env-file "$src/.env" -p meeteam-defense -f "$src/compose.yaml" -f $overlay up -d --build --wait --wait-timeout 180 db init api
Invoke-RestMethod http://localhost:28081/api/health
```

Веб-адрес — http://localhost:28081. В этом режиме учебные карточки создаёт подготовка через администраторский API. Worker нужен для автоматического импорта. Если нужно проверить полный Compose, запустите также сервис `worker` теми же параметрами проекта. Для повторного запуска используйте существующий `.env`. Начальный пароль не меняется после первого старта существующей БД.

## Создать два набора для показа или прогнать тесты

Нужны Node.js 20+ и Playwright. Установите Playwright в отдельную папку инструментов. Сохранённые доказательства относятся к Chromium, указанному в [журнале среды](evidence/environment.txt). Из корня репозитория:

```powershell
npm install --prefix ./artifacts/prototype-tools playwright@1.56.1
& ./artifacts/prototype-tools/node_modules/.bin/playwright.cmd install chromium
$env:PLAYWRIGHT_MODULE = (Resolve-Path './artifacts/prototype-tools/node_modules/playwright').Path
$env:MEETEAM_ISOLATED = 'yes'
$env:MEETEAM_TEST_URL = 'http://localhost:28081'
$env:ADMIN_EMAIL = 'admin@meeteam.local'
$env:ADMIN_PASSWORD = $adminPassword
node docs/prototype/tests/browser.cjs --prepare
```

Режим `--prepare` создаёт два учебных набора с независимыми аккаунтами и печатает адреса и временные пароли только в терминал. Откройте адреса в отдельных профилях и пройдите [сценарий](../README.md). Не включайте эти пароли в запись экрана. Подготовка допускается только на отдельном локальном стенде.

Запуск той же команды без `--prepare` создаёт свежие данные и выполнит A, B и повтор A. По умолчанию сохраняет скриншоты в `tests/evidence` относительно `docs/prototype`. Для дополнительных прогонов укажите `MEETEAM_EVIDENCE` как отдельную папку, чтобы не перезаписать представленный набор. Если используется выделенный localhost-стенд через Caddy, примените [локальный HTTPS-override](compose.https-override.yaml) к [production Compose](../deploy/compose.production.yaml). Переменные `MEETEAM_TEST_URL` и `APP_ORIGIN` тогда соответствуют адресу `https://localhost:28443`. `MEETEAM_TEST_CA` должен указывать на извлечённый локальный CA Caddy. HTTP-проверка цепочки проводится отдельно, в браузерном прогоне разрешён сертификат только в выделенных тестовых контекстах.

Для тестов Go подготовьте отдельную PostgreSQL, установите `TEST_DATABASE_URL` и выполните `go test -count=1 -v ./...` из чистой копии. При отсутствии переменной тесты с PostgreSQL пропускаются. [Тесты заявок и состава](../../../internal/prototype/recruitment_rules_test.go) · [Тесты доступа и лаборатории](../../../internal/prototype/review_test.go)

## Доказательства

- [Кейсы и прогоны](results.yaml) включают успешные результаты, один фактический сбой и повтор после исправления.
- [Браузерный журнал](evidence/browser-run.json) показывает три полных прохода, проверку профиля, модерации и лаборатории.
- [HTTP-результат гонки и восстановления](evidence/http-smoke.json) и [вывод Go](evidence/go-pass.txt) подтверждают состояние места, 200/409 и сохраняемый состав.
- [Повтор после устранения сбоя](evidence/origin-retest.json) содержит request_id и контрольную сумму одного и того же тела. До исправления порт в адресе браузера не совпал с APP_ORIGIN. После согласования конфигурации та же сессия и заявка получили 200.
