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
| GET | /api/audit | родитель | Журнал: child_id, entity, entity_id, actor_id, before_id, limit |

### Оценки, выплаты, баланс

| Метод | Путь | Кто | Назначение |
|---|---|---|---|
| POST | /api/grades/preview | родитель | Сумма и раскладка до сохранения |
| POST | /api/grades | родитель | Одна оценка или `{"grades":[...]}` пачкой (атомарно) |
| GET, PUT, DELETE | /api/grades/{id} | просмотр по правам; правка в окне 14 дней | Карточка с раскладкой множителей |
| GET | /api/children/{id}/grades | по правам | Фильтры: year_id, from, to, subject_id, work_type_id, value, final, limit, offset |
| POST | /api/payouts | родитель | Выплата; academic_year_id по умолчанию — год даты или только что закончившийся |
| PUT, DELETE | /api/payouts/{id} | родитель, в окне 14 дней | |
| GET | /api/children/{id}/payouts | по правам | `year_id` |
| GET | /api/children/{id}/balance | по правам | Баланс за год (по умолчанию текущий) |
| GET | /api/children/{id}/balances | по правам | Все годы: текущий и архив |
| GET, PUT | /api/children/{id}/years/{year}/subjects | по правам / родитель | Список предметов ребёнка на год; `copy_from_year_id` переносит из прошлого |

Окно правки: запись можно менять в день ввода и следующие 13 дней (`editable_until` в ответе), с 15-го дня сервер отвечает `423 edit_window_closed`.

### Аналитика

Средний балл: Σ(оценка × K школы) / Σ(K школы). Четвертные и годовые оценки в средний, тренд и прогноз не входят, они показываются отдельно в `finals`.
Диапазон: `year_id` (по умолчанию текущий год), `period_id`, `from`, `to` (сужают диапазон).

| Метод | Путь | Что возвращает |
|---|---|---|
| GET | /api/children/{id}/analytics/summary | Средний и распределение по предметам и в целом, разрез по видам работ, серии |
| GET | /api/children/{id}/analytics/trend | Средний по неделям для каждого предмета, отметка `dropped` |
| GET | /api/children/{id}/analytics/forecast | Прогноз итоговой за период (по умолчанию текущая четверть), сколько пятёрок до следующей оценки |
| GET | /api/children/{id}/analytics/compare?kind=period\|year\|month | Текущий против прошлого |
| GET | /api/children/{id}/analytics/balance | Накопительно по неделям за год: награды, штрафы, выплачено, остаток |
| GET | /api/children/{id}/analytics/attention | Предметы для еженедельной сводки: просел или ниже порога |

Из любого отчёта к оценкам ведёт `GET /api/children/{id}/grades` с теми же фильтрами.

### Файлы

| Метод | Путь | Кто | Назначение |
|---|---|---|---|
| POST | /api/files | multipart: `file`, `kind`=avatar\|photo, `user_id`, `child_id`, `grade_id`, `caption` | Загрузка; фото уменьшается, EXIF (в том числе геолокация) удаляется, делается превью |
| GET | /api/files/{id}[?thumb=1] | по правам | Файл отдаётся только через приложение |
| DELETE | /api/files/{id} | автор или родитель | |
| GET | /api/children/{id}/files | по правам | Фото ребёнка, `grade_id` |
| GET | /api/files/usage | родитель | Занято, квота, лимит файла |

### Резервные копии (админ)

| Метод | Путь | Назначение |
|---|---|---|
| GET, PUT | /api/backups/settings | Расписание (день, время), сколько хранить, пароль шифрования, места хранения: `local`, `s3`, `webdav`. Секреты не возвращаются |
| GET | /api/backups | Последние запуски со статусом по каждому месту |
| POST | /api/backups | Сделать копию сейчас |
| GET | /api/backups/targets/{idx}/archives | Копии в месте хранения |
| POST | /api/backups/restore | Восстановить: multipart `file` + `passphrase` или JSON `{target, name, passphrase}`. Архив проверяется, приложение перезапускается и подменяет данные; прежние данные остаются в `data/before-restore-*` |

Архив: `school-rewards-ГГГГММДД-ччммсс.tar.gz.age` (снимок базы через VACUUM INTO, файлы, ключ шифрования секретов), зашифрован паролем (age, scrypt). Без пароля восстановить копию нельзя.

### Уведомления

| Метод | Путь | Назначение |
|---|---|---|
| GET | /api/push | Публичный VAPID-ключ, число подписанных устройств, открыт ли сайт по HTTPS |
| POST | /api/push/subscriptions | Подписать устройство: `PushSubscription.toJSON()` из браузера |
| DELETE | /api/push/subscriptions | `{endpoint}` |
| POST | /api/push/test | Тестовое уведомление себе |

Еженедельная сводка уходит в день и время из `/api/settings` (`digest_weekday`, `digest_time`, по умолчанию воскресенье 18:00): ребёнку и тем же списком родителям и наблюдателям по их детям. Каналы: push, если `notify_push`, и почта, если `notify_email`; `notify_digest=false` отключает сводку. Нажатие открывает `/analytics?child=…&subjects=…`. С 15 августа родителям приходит напоминание создать следующий учебный год.
