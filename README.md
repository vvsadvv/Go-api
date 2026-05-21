# API организационной структуры

REST API на Go для работы с подразделениями и сотрудниками. Проект использует `net/http`, `GORM`, PostgreSQL, SQL-миграции через `goose`, Docker и `docker-compose`.

## Что реализовано

- создание подразделений с проверкой уникальности имени в пределах одного родителя;
- создание сотрудников внутри подразделения;
- получение подразделения вместе с сотрудниками и поддеревом до заданной глубины;
- перенос подразделения в другое место дерева с защитой от циклов;
- удаление подразделения в режимах `cascade` и `reassign`;
- логгирование HTTP-запросов;
- интеграционный HTTP-тест через `httptest` и `testify`.

## Структура проекта

```text
cmd/server           # точка входа
internal/app         # сборка приложения
internal/config      # конфигурация через env
internal/db          # подключение к PostgreSQL
internal/domain      # модели и ошибки
internal/handler     # HTTP-обработчики
internal/httpx       # общие HTTP-хелперы
internal/repository  # работа с БД через GORM
internal/service     # бизнес-логика
migrations           # goose SQL migrations
```

## Запуск через Docker Compose

```bash
docker compose up --build
```

После старта API доступно на `http://localhost:8080`.

Ожидаемые признаки успешного старта:

- контейнер `db` перешёл в статус `healthy`;
- в логах `api` нет ошибок подключения к PostgreSQL;
- `goose` применил миграцию `00001_init.sql`;
- API отвечает на запросы по `http://localhost:8080`.

Важно:

- переменную `DATABASE_DSN` на хост-машине задавать не нужно;
- значение передаётся сервису `api` из `docker-compose.yml`;


## Локальный запуск без Docker

1. Поднимите PostgreSQL.
2. Скопируйте `.env.example` в `.env` или экспортируйте переменные окружения.
3. Примените миграции:

```bash
goose -dir migrations postgres "$DATABASE_DSN" up
```

4. Запустите сервер:

```bash
go run ./cmd/server
```

## Основные эндпоинты

- `POST /departments/`
- `POST /departments/{id}/employees/`
- `GET /departments/{id}?depth=1&include_employees=true`
- `PATCH /departments/{id}`
- `DELETE /departments/{id}?mode=cascade`
- `DELETE /departments/{id}?mode=reassign&reassign_to_department_id=2`

## Примеры запросов

Создать подразделение:

```bash
curl -X POST http://localhost:8080/departments/ \
  -H "Content-Type: application/json" \
  -d '{"name":"Backend"}'
```

Создать сотрудника:

```bash
curl -X POST http://localhost:8080/departments/1/employees/ \
  -H "Content-Type: application/json" \
  -d '{"full_name":"Иван Петров","position":"Go Developer","hired_at":"2024-06-01"}'
```

Получить дерево подразделения:

```bash
curl "http://localhost:8080/departments/1?depth=2&include_employees=true"
```



## Тесты

```bash
go test ./...
```

Ожидаемый результат:

- пакет `internal/handler` проходит со статусом `ok`;
- в выводе нет строк `FAIL`.

## Как проверить проект

Ниже короткий сценарий, по которому можно быстро проверить соответствие ТЗ.

### 1. Поднять проект

```bash
docker compose up --build
```

Что должно получиться:

- PostgreSQL запускается без ошибок;
- миграция применяется автоматически при старте `api`;
- сервис слушает `localhost:8080`.

### 2. Создать корневое подразделение

```bash
curl -i -X POST http://localhost:8080/departments/ \
  -H "Content-Type: application/json" \
  -d '{"name":"Engineering"}'
```

Что должно быть в ответе:

- статус `201 Created`;
- JSON с полями `id`, `name`, `parent_id`, `created_at`;
- `name = "Engineering"`;
- `parent_id = null`.

Пример:

```json
{
  "id": 1,
  "name": "Engineering",
  "parent_id": null,
  "created_at": "2026-05-21T12:00:00Z"
}
```

### 3. Создать дочернее подразделение

```bash
curl -i -X POST http://localhost:8080/departments/ \
  -H "Content-Type: application/json" \
  -d '{"name":"Backend","parent_id":1}'
```

Что должно быть в ответе:

- статус `201 Created`;
- `parent_id = 1`.

### 4. Проверить уникальность имени в пределах одного parent

```bash
curl -i -X POST http://localhost:8080/departments/ \
  -H "Content-Type: application/json" \
  -d '{"name":"Backend","parent_id":1}'
```

Что должно быть в ответе:

- статус `409 Conflict`;
- ошибка про дублирование имени подразделения.

### 5. Создать сотрудника

```bash
curl -i -X POST http://localhost:8080/departments/1/employees/ \
  -H "Content-Type: application/json" \
  -d '{"full_name":"Ivan Petrov","position":"Head of Engineering","hired_at":"2024-02-12"}'
```

Что должно быть в ответе:

- статус `201 Created`;
- JSON с полями `id`, `department_id`, `full_name`, `position`, `hired_at`, `created_at`;
- `department_id = 1`.

### 6. Проверить ошибку при создании сотрудника в несуществующем подразделении

```bash
curl -i -X POST http://localhost:8080/departments/999/employees/ \
  -H "Content-Type: application/json" \
  -d '{"full_name":"Ghost User","position":"Unknown"}'
```

Что должно быть в ответе:

- статус `404 Not Found`.

### 7. Получить дерево подразделения

```bash
curl -i "http://localhost:8080/departments/1?depth=1&include_employees=true"
```

Что должно быть в ответе:

- статус `200 OK`;
- корневой объект в поле `department`;
- сотрудники в поле `employees`;
- дочерние подразделения в поле `children`;
- если сотрудников нет, при `include_employees=true` поле `employees` приходит как пустой массив `[]`.

Пример структуры:

```json
{
  "department": {
    "id": 1,
    "name": "Engineering",
    "parent_id": null,
    "created_at": "2026-05-21T12:00:00Z"
  },
  "employees": [
    {
      "id": 1,
      "department_id": 1,
      "full_name": "Ivan Petrov",
      "position": "Head of Engineering",
      "hired_at": "2024-02-12",
      "created_at": "2026-05-21T12:05:00Z"
    }
  ],
  "children": [
    {
      "department": {
        "id": 2,
        "name": "Backend",
        "parent_id": 1,
        "created_at": "2026-05-21T12:01:00Z"
      },
      "employees": [],
      "children": []
    }
  ]
}
```

### 8. Проверить ограничение depth

```bash
curl -i "http://localhost:8080/departments/1?depth=6"
```

Что должно быть в ответе:

- статус `400 Bad Request`.

### 9. Проверить защиту от циклов

Попытка сделать корневое подразделение дочерним для собственного потомка:

```bash
curl -i -X PATCH http://localhost:8080/departments/1 \
  -H "Content-Type: application/json" \
  -d '{"parent_id":2}'
```

Что должно быть в ответе:

- статус `409 Conflict`;
- ошибка про цикл в дереве.

### 10. Проверить каскадное удаление

```bash
curl -i -X DELETE "http://localhost:8080/departments/1?mode=cascade"
```

Что должно быть в ответе:

- статус `204 No Content`.

Дальше можно проверить:

```bash
curl -i http://localhost:8080/departments/1
```

Ожидаемо:

- статус `404 Not Found`;
- подразделение удалено;
- его сотрудники и дочерние подразделения тоже удалены каскадно.

### 11. Проверить удаление в режиме reassign

Создать два подразделения и сотрудника:

```bash
curl -X POST http://localhost:8080/departments/ -H "Content-Type: application/json" -d '{"name":"Sales"}'
curl -X POST http://localhost:8080/departments/ -H "Content-Type: application/json" -d '{"name":"Support"}'
curl -X POST http://localhost:8080/departments/3/employees/ -H "Content-Type: application/json" -d '{"full_name":"Olga Ivanova","position":"Manager"}'
```

Удалить `Sales` с переводом сотрудников в `Support`:

```bash
curl -i -X DELETE "http://localhost:8080/departments/3?mode=reassign&reassign_to_department_id=4"
```

Что должно быть в ответе:

- статус `204 No Content`.

Дальше проверить:

```bash
curl -i "http://localhost:8080/departments/4?depth=1&include_employees=true"
```

Ожидаемо:

- сотрудник `Olga Ivanova` находится уже в подразделении `Support`.
