# Схемы фактической сборки

Снимок кода `8741b23`.

| Файл | Область |
| --- | --- |
| [context.mmd](context.mmd) | Роли, система и внешние площадки. Тёмный внешний блок — отдельная система. Перейти к регистрации можно по ссылке организатора |
| [containers.mmd](containers.mmd) | Граница Meeteam, SPA, API, worker и PostgreSQL. Плашки внутри границы — контейнеры приложения. Цилиндр — хранилище |
| [components-api.mmd](components-api.mmd) | HTTP-контроллер, зоны ответственности API и зависимости. Компоненты на светлых плашках исполняются внутри процесса API |
| [components-worker.mmd](components-worker.mmd) | Планирование, импорт, адаптеры и транзакция публикации. Лаборатория источников находится в API |
| [deployment.mmd](deployment.mmd) | Целевой Linux, Caddy, контейнеры, сеть, тома и порты |
| [path.yaml](path.yaml) | Шаги S-01, идентификаторы контейнеров, ресурсы, бюджеты и архитектурные риски |
| [Draw.io](C4-architecture.drawio) | Редактируемая версия шести листов, включая локальное развёртывание |

Стрелка направлена от инициатора действия. В Container и Deployment подпись содержит назначение связи и протокол там, где проходят сетевые запросы.

Снимки из Draw.io: [контекст](evidence/context.png) · [контейнеры](evidence/containers.png) · [API](evidence/components-api.png) · [worker](evidence/components-worker.png) · [локально](evidence/deployment-local.png) · [production](evidence/deployment.png).
