
# 🎬 Concurrent Cinema Ticket Booking System

A high-concurrency cinema seat-booking system built with **Go, Redis, and Vanilla JavaScript**. Designed to prevent double-booking under heavy concurrent traffic using atomic Redis operations, temporary seat reservations, and session-based booking management.

The project demonstrates concurrency handling in Go, distributed locking concepts, Redis TTL management, clean architecture, and real-time seat availability updates.

---

## ✨ Features

### 🔒 Atomic Seat Reservation

- Uses Redis `SET NX EX` to atomically reserve seats.
- Guarantees that only one concurrent request can successfully acquire a particular seat.
- Prevents double-booking across multiple application instances.
- Automatically expires abandoned reservations.

### ⏳ Session-Based Booking Lifecycle

| Operation | Description |
|---|---|
| **Hold** | Temporarily reserves a seat for 2 minutes. |
| **Confirm** | Permanently confirms an active reservation. |
| **Release** | Cancels an active reservation and immediately frees the seat. |
| **Expire** | Automatically releases abandoned reservations through Redis TTL. |

Each successful hold generates a unique `session_id` and an `expires_at` timestamp.

### 🧵 Concurrency Implementations

The project demonstrates three different storage implementations through a common `BookingStore` interface:

- **MemoryStore:** Basic in-memory implementation using Go maps.
- **ConcurrentStore:** Thread-safe in-memory implementation using `sync.RWMutex`.
- **RedisStore:** Distributed, TTL-aware implementation using Redis atomic operations.

### 🚀 High-Concurrency Testing

Includes a stress test that launches **100,000 goroutines** competing for the same seat.

`TestConcurrentBooking_ExactlyOneWins` verifies that:

- Exactly 1 goroutine successfully reserves the seat.
- The remaining 99,999 requests fail.
- Atomic counters track successful and failed reservations.

### 🖥️ Interactive Web Interface

A lightweight frontend built with HTML, CSS, and JavaScript.

- Movie selection.
- Interactive cinema seat grid.
- Color-coded seat availability.
- Live seat updates through 2-second polling.
- Personal reservation indicators.
- Checkout countdown timer.
- Hold, confirm, and release actions.

---

## 🛠️ Tech Stack

| Technology | Purpose |
|---|---|
| Go | Backend and concurrency management |
| Redis 7 | Atomic reservations and temporary holds |
| go-redis/v9 | Redis client |
| UUID v4 | Unique booking and session identifiers |
| net/http | HTTP server and API routing |
| HTML, CSS, JavaScript | Interactive frontend |
| Docker Compose | Local infrastructure |
| Redis Commander | Redis data inspection |

---

## 🏗️ Architecture

The application follows a layered architecture with a storage abstraction.

```text
                 ┌──────────────────────┐
                 │    Web Frontend      │
                 │   HTML / CSS / JS    │
                 └──────────┬───────────┘
                            │
                            ▼
                 ┌──────────────────────┐
                 │      HTTP API        │
                 │   Booking Handler    │
                 └──────────┬───────────┘
                            │
                            ▼
                 ┌──────────────────────┐
                 │   Booking Service   │
                 │    Business Logic   │
                 └──────────┬───────────┘
                            │
                            ▼
                 ┌──────────────────────┐
                 │    BookingStore      │
                 │     Interface        │
                 └──────────┬───────────┘
                            │
             ┌──────────────┼──────────────┐
             ▼              ▼              ▼
       ┌──────────┐  ┌────────────┐  ┌────────────┐
       │  Memory  │  │ Concurrent │  │   Redis    │
       │  Store   │  │   Store    │  │   Store    │
       └──────────┘  └────────────┘  └────────────┘
```

---

## 📂 Project Structure

```text
cinema-ticket-booking/
│
├── cmd/
│   └── main.go
│
├── internal/
│   ├── adapters/
│   │   └── redis/
│   │       └── redis.go
│   │
│   ├── booking/
│   │   ├── domain.go
│   │   ├── service.go
│   │   ├── handler.go
│   │   ├── redis_store.go
│   │   ├── concurrent_store.go
│   │   ├── memory_store.go
│   │   └── service_test.go
│   │
│   └── utils/
│       └── utils.go
│
├── static/
│   └── index.html
│
├── docker-compose.yaml
├── go.mod
├── go.sum
└── README.md
```

---

## ⚙️ How It Works

### 1. Hold a Seat

When a user selects a seat, the backend attempts to acquire an atomic Redis reservation.

```go
SetArgs{
    Mode: "NX",
    TTL:  2 * time.Minute,
}
```

Redis only creates the key if it does not already exist.

If another user has already reserved the seat, the operation fails without overwriting the existing reservation.

A successful reservation returns:

```json
{
  "session_id": "unique-session-id",
  "expires_at": "2026-12-11T03:30:00Z"
}
```

### 2. Confirm a Booking

When the user confirms the reservation:

1. The backend validates the session.
2. It verifies that the session belongs to the requesting user.
3. Redis `PERSIST` removes the expiration from the reservation keys.
4. The booking status changes to `confirmed`.

The seat is now permanently reserved.

### 3. Release a Seat

When a user cancels a reservation:

1. The session is validated.
2. The associated seat key is identified.
3. Both the seat key and session key are deleted using Redis `DEL`.
4. The seat becomes available immediately.

### 4. Automatic Expiration

If a user does not confirm within 2 minutes, Redis automatically expires the temporary reservation keys.

The seat becomes available for another user without requiring a background cleanup process.

---

## 🗄️ Redis Key Design

The application maintains two Redis keys for each temporary reservation.

| Key | Value | TTL |
|---|---|---|
| `seat:{movieID}:{seatID}` | JSON booking object | 2 minutes |
| `session:{sessionID}` | Corresponding seat key | 2 minutes |

Example:

```text
seat:inception:A1
session:550e8400-e29b-41d4-a716-446655440000
```

**During confirmation:**

- Both keys are persisted using `PERSIST`.
- The seat is marked as confirmed.
- The reservation no longer expires automatically.

---

## 🌐 API Documentation

Base URL:

```text
http://localhost:8080
```

| Method | Endpoint | Description |
|---|---|---|
| GET | `/` | Serves the booking interface |
| GET | `/movies` | Returns available movies and seat dimensions |
| GET | `/movies/{movieID}/seats` | Returns seat availability |
| POST | `/movies/{movieID}/seats/{seatID}/hold` | Temporarily reserves a seat |
| PUT | `/sessions/{sessionID}/confirm` | Confirms a reservation |
| DELETE | `/sessions/{sessionID}` | Releases a reservation |

### Hold a Seat

**Request**

```http
POST /movies/inception/seats/A1/hold
Content-Type: application/json
```

```json
{
  "user_id": "user-123"
}
```

**Response (example)**

```json
{
  "session_id": "550e8400-e29b-41d4-a716-446655440000",
  "expires_at": "2026-12-11T03:30:00Z"
}
```

### Confirm a Booking

**Request**

```http
PUT /sessions/550e8400-e29b-41d4-a716-446655440000/confirm
Content-Type: application/json
```

```json
{
  "user_id": "user-123"
}
```

### Release a Booking

**Request**

```http
DELETE /sessions/550e8400-e29b-41d4-a716-446655440000
Content-Type: application/json
```

```json
{
  "user_id": "user-123"
}
```

---

## 🚀 Getting Started

### Prerequisites

Make sure you have installed:

- [Go 1.25+](https://go.dev/dl/)
- [Docker](https://www.docker.com/)
- Docker Compose

### 1. Clone the Repository

```bash
git clone https://github.com/YOUR_USERNAME/Concurrent-Cinema-Booking.git

cd Concurrent-Cinema-Booking
```

### 2. Start Redis

Start Redis and Redis Commander using Docker Compose:

```bash
docker compose up -d
```

Services:

| Service | URL |
|---|---|
| Redis | `localhost:6379` |
| Redis Commander | `http://localhost:8081` |

### 3. Run the Application

```bash
go mod download

go run ./cmd/main.go
```

Open the application:

```text
http://localhost:8080
```

Open multiple browser tabs to simulate different users competing for the same seats.

### 4. Run Tests

Ensure Redis is running before executing the Redis-backed concurrency test.

```bash
go test -v ./internal/booking/...
```

Run the race detector for Go concurrency checks:

```bash
go test -race ./internal/booking/...
```

---

## 🧪 Concurrency Test

The project includes a stress test:

```text
TestConcurrentBooking_ExactlyOneWins
```

It launches 100,000 goroutines competing for the same seat.

**Expected result:**

| Metric | Expected |
|---|---:|
| Total Goroutines | 100,000 |
| Successful Reservations | 1 |
| Failed Reservations | 99,999 |
| Double Bookings | 0 |

This test demonstrates the importance of atomic operations when multiple requests attempt to modify shared booking state concurrently.

---

## 🎨 Seat Availability Indicators

The frontend uses different colors to represent seat states:

| State | Description |
|---|---|
| 🟢 Available | Seat is available for reservation |
| 🔵 Your Hold | Temporarily reserved by you |
| 🟡 Other Hold | Reserved by another user |
| 🔴 Confirmed | Permanently booked |

Seat availability is refreshed every 2 seconds.

---

## 🔮 Future Improvements

- [ ] WebSocket-based real-time seat updates instead of polling.
- [ ] JWT-based authentication and authorization.
- [ ] Redis Lua scripts for atomic multi-key confirmation and release.
- [ ] Redis Cluster support.
- [ ] Payment gateway integration.
- [ ] Booking history and user profiles.
- [ ] Rate limiting and request validation.
- [ ] Integration and load testing.
- [ ] Prometheus metrics and Grafana dashboards.
- [ ] Kubernetes deployment.

---

## 📚 Concepts Demonstrated

This project explores practical backend engineering concepts:

- Goroutines and concurrent execution.
- Mutexes and read-write locks.
- Race conditions and synchronization.
- Atomic Redis operations.
- Distributed reservation management.
- TTL-based resource management.
- Session-based workflows.
- Interface-driven design.
- REST API development.
- High-concurrency stress testing.
- Docker-based infrastructure.

---

## 👨‍💻 Author

**Your Name**

Backend Developer | Go | Redis | Distributed Systems

GitHub: [Your GitHub Profile](https://github.com/YOUR_USERNAME)

---

## ⭐ Support

If you find this project useful or interesting, consider giving it a ⭐ on GitHub!

Contributions, suggestions, and feedback are welcome.

**Built with Go ❤️ and Redis.**
