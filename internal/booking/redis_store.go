package booking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const defaultHoldTTL = 2 * time.Minute

var (
	// Atomically reserves seat:{movieID}:{seatID} and creates session:{sessionID} with matching TTL.
	holdScript = redis.NewScript(`
if redis.call("EXISTS", KEYS[1]) == 1 then
	return 0
end
redis.call("SET", KEYS[1], ARGV[1], "PX", ARGV[2])
redis.call("SET", KEYS[2], KEYS[1], "PX", ARGV[2])
return 1
`)

	// Atomically verifies ownership, persists both keys, and marks the seat confirmed.
	confirmScript = redis.NewScript(`
local seatKey = redis.call("GET", KEYS[1])
if not seatKey then
	return {err = "NOT_FOUND"}
end
local val = redis.call("GET", seatKey)
if not val then
	return {err = "NOT_FOUND"}
end
local data = cjson.decode(val)
if data["UserID"] ~= ARGV[1] then
	return {err = "UNAUTHORIZED"}
end
if data["Status"] == "confirmed" then
	return val
end
data["Status"] = "confirmed"
data["ExpiresAt"] = nil
local updated = cjson.encode(data)
redis.call("SET", seatKey, updated)
redis.call("PERSIST", KEYS[1])
return updated
`)

	// Atomically verifies ownership and releases an unconfirmed hold.
	releaseScript = redis.NewScript(`
local seatKey = redis.call("GET", KEYS[1])
if not seatKey then
	return {err = "NOT_FOUND"}
end
local val = redis.call("GET", seatKey)
if not val then
	return {err = "NOT_FOUND"}
end
local data = cjson.decode(val)
if data["UserID"] ~= ARGV[1] then
	return {err = "UNAUTHORIZED"}
end
if data["Status"] == "confirmed" then
	return {err = "ALREADY_CONFIRMED"}
end
redis.call("DEL", seatKey, KEYS[1])
return "OK"
`)
)

// RedisStore implements session-based seat booking backed by Redis.
//
// Key design:
//
//	seat:{movieID}:{seatID}   → session JSON (TTL = held, no TTL = confirmed)
//	session:{sessionID}       → seat key     (reverse lookup)
type RedisStore struct {
	rdb *redis.Client
}

func NewRedisStore(rdb *redis.Client) *RedisStore {
	return &RedisStore{rdb: rdb}
}

// sessionKey builds the reverse-lookup key for a session.
func sessionKey(id string) string {
	return fmt.Sprintf("session:%s", id)
}

func (s *RedisStore) Book(b Booking) (Booking, error) {
	session, err := s.hold(b)
	if err != nil {
		return Booking{}, err
	}

	log.Printf("Session booked %v", session)

	return session, nil
}

func (s *RedisStore) ListBookings(movieID string) []Booking {
	pattern := fmt.Sprintf("seat:%s:*", movieID)
	var sessions []Booking

	ctx := context.Background()

	iter := s.rdb.Scan(ctx, 0, pattern, 0).Iterator()
	for iter.Next(ctx) {
		val, err := s.rdb.Get(ctx, iter.Val()).Result()
		if err != nil {
			continue
		}
		session, err := parseSession(val)
		if err != nil {
			continue
		}
		sessions = append(sessions, session)
	}

	return sessions
}

func (s *RedisStore) hold(b Booking) (Booking, error) {
	id := uuid.New().String()
	now := time.Now()
	expiresAt := now.Add(defaultHoldTTL)
	ctx := context.Background()
	key := fmt.Sprintf("seat:%s:%s", b.MovieID, b.SeatID)

	b.ID = id
	b.Status = "held"
	b.ExpiresAt = expiresAt
	val, err := json.Marshal(b)
	if err != nil {
		return Booking{}, err
	}

	res, err := holdScript.Run(
		ctx,
		s.rdb,
		[]string{key, sessionKey(id)},
		string(val),
		defaultHoldTTL.Milliseconds(),
	).Int()
	if err != nil {
		return Booking{}, err
	}
	if res == 0 {
		return Booking{}, ErrSeatAlreadyBooked
	}

	return Booking{
		ID:        id,
		MovieID:   b.MovieID,
		SeatID:    b.SeatID,
		UserID:    b.UserID,
		Status:    "held",
		ExpiresAt: expiresAt,
	}, nil
}

func parseSession(val string) (Booking, error) {
	var data Booking
	if err := json.Unmarshal([]byte(val), &data); err != nil {
		return Booking{}, err
	}
	return Booking{
		ID:      data.ID,
		MovieID: data.MovieID,
		SeatID:  data.SeatID,
		UserID:  data.UserID,
		Status:  data.Status,
	}, nil
}

// Confirm converts a held session into a permanent booking.
// Removes the TTL so the key never expires.
func (s *RedisStore) Confirm(ctx context.Context, sessionID string, userID string) (Booking, error) {
	res, err := confirmScript.Run(ctx, s.rdb, []string{sessionKey(sessionID)}, userID).Text()
	if err != nil {
		return Booking{}, mapScriptError(err)
	}

	return parseSession(res)
}

func (s *RedisStore) Release(ctx context.Context, sessionID string, userID string) error {
	_, err := releaseScript.Run(ctx, s.rdb, []string{sessionKey(sessionID)}, userID).Result()
	if err != nil {
		return mapScriptError(err)
	}
	return nil
}

func mapScriptError(err error) error {
	if errors.Is(err, redis.Nil) {
		return ErrSessionNotFound
	}
	switch err.Error() {
	case "NOT_FOUND":
		return ErrSessionNotFound
	case "UNAUTHORIZED":
		return ErrUnauthorized
	case "ALREADY_CONFIRMED":
		return ErrAlreadyConfirmed
	default:
		return err
	}
}
