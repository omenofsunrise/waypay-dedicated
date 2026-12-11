# waypay-dedicated

## Авторизация API

Сервер проверяет access token доверенного издателя. Настройте переменные окружения
перед запуском `go run ./cmd/server`.

| Переменная | Значение |
|---|---|
| `DATABASE_URL` | Строка подключения к PostgreSQL |
| `AUTH_ISSUER` | Ожидаемое значение `iss` в JWT |
| `AUTH_AUDIENCE` | Ожидаемая аудитория `aud` этого инстанса |
| `AUTH_PUBLIC_KEY_FILE` | Путь к публичному RSA-ключу издателя в PEM (от 2048 бит) |

Клиент передаёт `Authorization: Bearer <access-token>`. Сервер принимает JWT
с подписью RS256, действующим `exp` и непустым `sub`. Издатель передаёт
`roles` и `permissions` как массивы строк. Например, роль `persons_viewer`
даёт доступ на чтение `/persons`. Право `extensions.manage` зарезервировано
для роли `admin` всего инстанса. Издатель должен назначать эту роль только
администраторам этого инстанса. При общем издателе задайте отдельную аудиторию
для каждого инстанса.

## Пакеты расширений

Пакет `.wpmod` содержит ZIP с исполняемым файлом `module`, SQL-файлами
из `migrations/`, манифестом и подписью `manifest.sig`. Подпись Ed25519
покрывает манифест целиком, включая SHA-256 исполняемого файла и каждой миграции.
Поддерживаются Linux, macOS и Windows на `amd64` и `arm64`.

Пример исходного `manifest.json` для каталога расширения.

```json
{
  "format": 1,
  "id": "person-notes",
  "version": "1.1.0",
  "kernel_api": ">=1.0.0 <2.0.0",
  "platform": { "os": "linux", "arch": "amd64" },
  "requires": { "persons": ">=1.0.0 <2.0.0" },
  "conflicts": { "legacy-notes": "*" },
  "permissions": ["persons.read"],
  "migrations": [{ "version": 1, "path": "migrations/001_notes.sql" }]
}
```

Команда `pack` добавляет в манифест поле `files` с контрольными суммами.
В диапазонах можно использовать точную версию, `*` или несколько сравнений,
объединённых пробелами. Поддерживаются `=`, `>`, `>=`, `<` и `<=`.
Запрошенные права подписываются вместе с манифестом.

### Подпись в CI

Для workflow **Build and sign extension** создайте в GitHub окружение
`extension-signing`. Ограничьте его защищённой основной веткой, включите
Required reviewers и сохраните приватный ключ Ed25519 в секрете окружения
`EXTENSION_SIGNING_KEY` в формате PKCS#8 PEM. Публичный ключ для серверов
можно экспортировать командой `openssl pkey -in private.pem -pubout -out public.pem`.
Запустите workflow на коммите из основной ветки и передайте путь к каталогу
расширения с `manifest.json` и Go-пакетом `main`. После одобрения GitHub
соберёт модуль под указанную платформу и выдаст артефакт `signed-extension`.
[Настройка окружений GitHub Actions](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments)

### Набор расширений инстанса

На хосте инстанса выполните `lock`, перечислив **все** выбранные пакеты.
Используйте отдельный каталог для каждого инстанса и учётную запись сервера
или дайте ей доступ на чтение каталога и файлов.

```sh
go run ./cmd/extension lock -dir /srv/waypay/extensions -key public.pem ./person-notes.wpmod
go run ./cmd/extension verify -dir /srv/waypay/extensions -key public.pem
```

`lock` проверяет пакеты и совместимость всего набора, копирует артефакты по
их SHA-256 и сохраняет в `extensions.lock.json` точный ID, версию и SHA-256
каждого пакета. При ошибке проверки предыдущий файл набора сохраняется.

Укажите для сервера `EXTENSIONS_DIR=/srv/waypay/extensions` и
`EXTENSIONS_PUBLIC_KEY_FILE=/path/to/public.pem`. При старте сервер повторяет
проверку набора до подключения к PostgreSQL. Хранение пакетов и проверка
набора готовы. Запуск внешних процессов и выполнение их миграций подключаются
на следующих этапах.
