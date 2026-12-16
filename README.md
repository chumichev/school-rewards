# school-rewards

Домашнее self-hosted приложение для учёта школьных оценок ребёнка, наград и штрафов во внутренней валюте семьи и реальных выплат.

Один бинарник на Go со встроенным веб-интерфейсом (PWA) и базой SQLite. Все данные лежат в одной папке `data/`.

## Установка

```sh
mkdir school-rewards && cd school-rewards
curl -O https://raw.githubusercontent.com/chumichev/school-rewards/main/docker-compose.yml
docker compose up -d
```

Откройте `http://<адрес-сервера>:8080` и пройдите мастер первого запуска.

Обновление: `docker compose pull && docker compose up -d`.

## Настройки окружения

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `TZ` | `Europe/Moscow` | Часовой пояс: «сегодня», окно правок, расписания |
| `SR_ADDR` | `:8080` | Адрес HTTP-сервера |
| `SR_DATA_DIR` | `/data` в образе | База, файлы, ключи, локальные копии |
| `SR_PUBLIC_URL` | — | Внешний адрес для ссылок в письмах |
| `SR_TLS` | `off` | `autocert` — встроенный Let's Encrypt (нужны порты 80 и 443) |
| `SR_DOMAIN` | — | Домен для `autocert` |
| `SR_TRUST_PROXY` | — | `1`, если приложение стоит за reverse proxy |

Всё остальное (SMTP, бэкапы, справочники, валюта) настраивается в самом приложении.

Push-уведомления и установка PWA работают только по HTTPS: используйте `SR_TLS=autocert` или reverse proxy (Caddy, Traefik, Nginx Proxy Manager).

## Разработка

```sh
make test   # go vet + тесты
make run    # сборка и запуск с данными в ./data
```

API описан в [docs/api.md](docs/api.md).
