# Проверка магазина на тестовом инстансе

Оба примера имеют версию 1.0.0 и платформу linux/amd64. В Dedicated нужны встроенные модули workspace и installments. Пользователю для установки нужно право extensions.manage, для просмотра виджетов — installments.read.

1. В Platform настройте STORE_PUBLIC_KEY_FILE и STORE_ADMIN_IDS. У существующего Dedicated проверьте EXTENSIONS_CATALOG_URL=platform, EXTENSIONS_PUBLIC_KEY_FILE и постоянный каталог EXTENSIONS_DIR. Обе стороны должны доверять открытому ключу выпуска.
2. Запустите workflow **Build and sign extension** дважды на основной ветке с проверенными исходниками. Для source укажите сначала examples/portfolio, затем examples/contract-balance. Из каждого артефакта извлеките extension.wpmod и сохраните под соответствующим именем portfolio.wpmod или contract-balance.wpmod.
3. Для первой публикации запустите в Bash из папки с двумя пакетами следующий блок. Введите access token администратора магазина WayPay Platform. Команды создают две публичные бесплатные карточки в тестовой Platform и публикуют подписанные версии. Если карточки с такими ID уже используются, проверьте их перед запуском: PUT заменяет данные карточки. При повторной загрузке существующей версии API возвращает 409.

```bash
(
  set -euo pipefail
  api=https://platform-test.waypay.one/api/v1/admin/extensions
  read -rsp 'WayPay Platform access token: ' token
  echo
  for module in portfolio contract-balance; do
    case "$module" in
      portfolio) title='Собираемость' ;;
      contract-balance) title='Остаток по договору' ;;
    esac
    url="$api/$module"
    auth="Authorization: Bearer $token"
    body=$(jq -nc --arg name "$title" '{name:$name,description:$name,visibility:"public",price_kopecks:0,published:true}')
    curl -fsS -X PUT -H "$auth" -H 'Content-Type: application/json' -d "$body" "$url"
    release=$(curl -fsS -H "$auth" -H 'Content-Type: application/octet-stream' --data-binary "@$module.wpmod" "$url/releases" | jq -er .id)
    curl -fsS -X PATCH -H "$auth" -H 'Content-Type: application/json' -d '{"published":true}' "$url/releases/$release"
  done
)
```

4. Откройте расширения выбранного Dedicated. Установите «Собираемость», дождитесь готовности и затем установите «Остаток по договору». Обновите страницу и откройте договор. Должны появиться доля оплаченной суммы и остаток в рублях. Отключите «Собираемость» и обновите страницу. Остаток должен сохраниться, а доля оплаты исчезнуть.