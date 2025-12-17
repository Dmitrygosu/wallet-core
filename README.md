# Wallet Core

![Go Version](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat&logo=go)
[![Go Report Card](https://goreportcard.com/badge/github.com/Dmitrygosu/wallet-core)](https://goreportcard.com/report/github.com/Dmitrygosu/wallet-core)
![License](https://img.shields.io/badge/license-MIT-blue)

**Wallet Core** — отказоустойчивый микросервис для проведения финансовых транзакций.
Спроектирован для обработки денежных операций с гарантиями целостности данных (ACID) и защитой от конкурентных изменений.

---

## 🏗 Архитектура

Проект построен на принципах **Clean Architecture** и **Domain-Driven Design (DDD)**.
Внешние зависимости (БД, HTTP) изолированы от бизнес-логики.

| Слой | Описание | Путь |
|------|----------|------|
| **Delivery** | Входная точка HTTP (Gin). Валидация запросов, маппинг ответов. | `internal/delivery` |
| **Service** | Сценарии использования (Use Cases). Транзакционная оркестрация. | `internal/app` |
| **Domain** | Чистая бизнес-логика. Сущности `Wallet` и `Money`. | `internal/model` |
| **Repository** | Работа с базой данных (PostgreSQL). | `internal/repository` |

## 🚀 Ключевые возможности

### 🛡 Надежность данных
*   **Атомарные транзакции**: Все переводы выполняются в рамках одной ACID-транзакции PostgreSQL (уровень изоляции `Read Committed`).
*   **Оптимистические блокировки (Optimistic Locking)**: Используется версионирование (`version` column) для предотвращения состояния гонки (Race Conditions) при параллельных обновлениях баланса.
*   **Идемпотентность**: (В планах) Поддержка идемпотентности на уровне API.

### ⚙️ Технологический стек
*   **Язык**: Go 1.22
*   **Database**: PostgreSQL 15 (драйвер `pgx/v5` с пулом соединений).
*   **Framework**: Gin (Web), Viper (Config), Zap (Logging).
*   **DevOps**: Docker Compose, Makefile, GitHub Actions (CI).

---

## 🛠 Запуск проекта:

### Требования
*   Docker & Docker Compose
*   Make (опционально)

### Быстрый старт

1. **Поднять инфраструктуру и приложение:**
   ```bash
   make docker-up
   ```
   Приложение будет доступно по адресу `http://localhost:8080`.

2. **Запустить тесты (Unit & Integration):**
   ```bash
   make test
   ```

3. **Остановить:**
   ```bash
   make docker-down
   ```

---

## 🔌 API Reference

### 1. Создание кошелька (Create Wallet)

Регистрация нового счета для пользователя.

- **URL**: `/api/v1/wallets`
- **Method**: `POST`

**Request Body:**
```json
{
  "owner_id": "550e8400-e29b-41d4-a716-446655440000",
  "currency": "USD"
}
```

**Response (201 Created):**
```json
{
  "id": "a1b2c3d4-...",
  "owner_id": "550e8400-...",
  "balance": 0,
  "currency": "USD",
  "created_at": "2024-01-01T12:00:00Z"
}
```

### 2. Пополнение баланса (Deposit)

Внесение средств на счет (из внешней системы).

- **URL**: `/api/v1/wallets/deposit`
- **Method**: `POST`

**Request Body:**
```json
{
  "wallet_id": "a1b2c3d4-...",
  "amount": 1000.50,
  "currency": "USD"
}
```

### 3. Перевод средств (Transfer)

Перевод между двумя кошельками системы.

- **URL**: `/api/v1/transfers`
- **Method**: `POST`

**Request Body:**
```json
{
  "from_wallet_id": "a1b2c3d4-...",
  "to_wallet_id": "e5f6g7h8-...",
  "amount": 100.00,
  "currency": "USD"
}
```

**Ошибки:**
*   `400 Bad Request`: Неверный формат данных.
*   `402 Payment Required`: Недостаточно средств.
*   `404 Not Found`: Кошелек не найден.
*   `409 Conflict`: Конфликт версий (попробуйте повторить запрос).

---
