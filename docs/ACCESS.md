# Доступ в Dedicated

## Роли и правила

В режиме Platform роль owner определяется по AUTH_OWNER_ID. Создать её через назначение сотруднику нельзя. Только владелец назначает admin, изменяет администраторов и устанавливает персональные исключения. Системные роли защищены от переименования и удаления. Admin и owner получают все зарегистрированные права. Проверка конкретной роли остаётся отдельной, поэтому для допуска обоих перечислите обе роли. Worker не получает прав автоматически. Сотруднику можно назначить несколько ролей.

В PostgreSQL роли и правила имеют отдельные каталоги roles и rules. Связи employee_roles, role_rules и employee_rules отвечают за членство, выдачу через роль и персональные решения. В режиме Platform блокировка сотрудника прекращает доступ. Персональный deny отменяет выдачу через роль, allow добавляет право, inherit удаляет исключение. Для персонального решения используйте PUT /employees/{id}/rule с телом `{"permission":"people.read","effect":"deny"}`. Назначать employees.manage и extensions.manage через эти связи нельзя.

GET /roles показывает роли и источник. GET /rules возвращает ключи и описания правил. GET /permissions оставлен для совместимости. В режиме внешнего издателя действуют подписанные роли и права JWT. Строка owner в списке ролей JWT не даёт статуса владельца.

## Политика в SDK

Поле Policy у Route и Command дополняет RequiredPerm. Метод Execute проверяет объявленное право операции и дополнительную политику Operation до вызова хуков. Для отдельного действия вызывайте проверку до побочных эффектов. Пример для обработчика, где c — контекст SDK, а department получен из сохранённой записи.

```go
policy := sdk.Policy{
    Roles: []string{"worker", "admin"},
    DenyRoles: []string{"sales.suspended"},
    Rules: []string{"sales.read"},
    Conditions: []sdk.Condition{{
        Attribute: "subject.department", Op: "eq", Other: "resource.department",
    }},
}
attrs := sdk.Attributes{Resource: map[string]string{"department": department}}
if !c.Authorize(r.Context(), policy, attrs) {
    http.Error(w, "forbidden", http.StatusForbidden)
    return
}
```

Достаточно одной роли из roles, требуются все rules и все conditions. Совпадение с любой deny_roles или deny_rules запрещает доступ. deny_rules проверяет наличие эффективного права. Пустая заданная политика и отсутствующий атрибут приводят к отказу. Для проверки доступны eq и ne и один из операндов value или other. Атрибуты subject включают id, membership_id, department и position. На маршруте ядро передаёт environment.method и environment.route. Ресурсные атрибуты берите из доверенной записи в обработчике. Для изменения проверяйте их внутри транзакции.

Для полей используйте отдельные списки разрешений на чтение и запись. ReadFields возвращает только разрешённые поля верхнего уровня. CanWrite проверяет все переданные ключи. Для вложенных объектов проверяйте каждый уровень. Отсутствие поля в карте запрещает его использование.

```go
fields := sdk.Fields{"amount": policy, "cost": {Roles: []string{"owner"}}}
visible := c.Authorize.ReadFields(r.Context(), fields, attrs, record)
allowed := c.Authorize.CanWrite(r.Context(), fields, attrs, "cost")
```

## Подписанные расширения

Фрагмент манифеста расширения catalog с дополнительной ролью и правилом.

```json
{
  "roles": ["catalog.agent"],
  "rules": [{"key":"catalog.read","description":"Просмотр каталога"}],
  "permissions": ["catalog.read"],
  "ui": {
    "api": 1, "title": "Каталог", "permission": "catalog.read",
    "policy": {"roles":["catalog.agent","admin","owner"]},
    "settings": {"limit":"Лимит"},
    "fields": {"limit":{"roles":["owner"]}}
  }
}
```

Коды новых ролей и правил начинаются с ID расширения и точки. Регистрация ничего не выдаёт пользователю. permissions перечисляет запрашиваемые права. Политика ui.policy дополняет обязательное право ui.permission. Для настроек ui.fields задаёт дополнительные ограничения на чтение и запись отдельных ключей. Остальные настройки наследуют доступ к интерфейсу. Запись настроек также требует extensions.manage. Доступны resource.module, resource.field и environment.method.

В hooks[].policy доступны resource.module и environment.hook. При отказе ядро не передаёт данные обработчику расширения. Для обязательного отказа всей операции выберите on_error abort. При удалении пакета его объявления помечаются неактивными. Отключение интерфейса в рабочем пространстве не удаляет пакет.

Тесты с PostgreSQL используют WAYPAY_TEST_DATABASE_URL и WAYPAY_PEOPLE_TEST_URL. Запускайте их только в тестовой базе.
