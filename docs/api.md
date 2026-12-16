# API

Все методы под `/api`, JSON. Изменяющие запросы требуют заголовок `X-CSRF-Token` из `GET /api/auth/me`.

| Метод | Путь | Кто | Назначение |
|---|---|---|---|
| GET | /api/health | все | Проверка живости |

### Вход и первый запуск

| Метод | Путь | Кто | Назначение |
|---|---|---|---|
| GET | /api/setup | все | Нужен ли мастер первого запуска, предлагаемый учебный год |
| POST | /api/setup | все, один раз | Админ, валюта, дети, предметы; создаёт текущий учебный год |
| POST | /api/auth/login | все | Вход по почте/логину и паролю или PIN |
| POST | /api/auth/logout | вошедшие | Выход |
| GET, PATCH | /api/auth/me | вошедшие | Профиль, CSRF-токен, смена пароля и уведомлений |
| GET, POST | /api/invite-tokens/{token} | все | Данные приглашения; принять и задать пароль |
| POST | /api/password-reset/{token} | все | Задать новый пароль по ссылке |

### Пользователи и приглашения

| Метод | Путь | Кто | Назначение |
|---|---|---|---|
| GET | /api/users, /api/users/{id} | по правам | Список и карточка |
| PATCH, DELETE | /api/users/{id} | админ; родитель — для детей | Роль, доступ наблюдателя к детям, PIN, временный пароль |
| POST | /api/users/{id}/password-reset | админ | Ссылка на сброс пароля |
| GET, POST | /api/children | родитель | Дети; создать ребёнка с логином и PIN |
| GET, POST | /api/invites | админ | Приглашения по почте |
| POST | /api/invites/{id}/resend | админ | Новая ссылка на 7 дней |
| DELETE | /api/invites/{id} | админ | Отозвать |

### Настройки и справочники

| Метод | Путь | Кто | Назначение |
|---|---|---|---|
| GET, PATCH | /api/settings | все / родитель | Валюта, пороги, расписание сводки, лимиты файлов |
| GET, PUT | /api/settings/smtp | админ | SMTP; пароль не возвращается |
| POST | /api/settings/smtp/test | админ | Тестовое письмо |
| GET | /api/catalog | все | Шкала, предметы, виды работ, учебные годы с четвертями, все версии |
| POST, DELETE | /api/scale-versions[/{id}] | родитель | Версии шкалы |
| POST, PATCH, DELETE | /api/subjects[/{id}] | родитель | Предметы (с оценками — только архив) |
| POST, DELETE | /api/subjects/{id}/weights[/{vid}] | родитель | Версии веса |
| POST, PATCH, DELETE | /api/work-types[/{id}] | родитель | Виды работ |
| POST, DELETE | /api/work-types/{id}/coefs[/{vid}] | родитель | Версии коэффициента |
| POST, PUT, DELETE | /api/years[/{id}] | родитель | Учебные годы |
| POST | /api/years/{id}/periods | родитель | Четверть внутри года |
| PUT, DELETE | /api/periods/{id} | родитель | Изменить, удалить четверть |
| GET | /api/audit | родитель | Журнал: child_id, entity, actor_id, before_id, limit |
