package booking

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type mockBookingStore struct {
	bookFn    func(b Booking) (Booking, error)
	listFn    func(movieID string) []Booking
	confirmFn func(ctx context.Context, sessionID string, userID string) (Booking, error)
	releaseFn func(ctx context.Context, sessionID string, userID string) error
}

func (m *mockBookingStore) Book(b Booking) (Booking, error) {
	return m.bookFn(b)
}

func (m *mockBookingStore) ListBookings(movieID string) []Booking {
	if m.listFn == nil {
		return nil
	}
	return m.listFn(movieID)
}

func (m *mockBookingStore) Confirm(ctx context.Context, sessionID string, userID string) (Booking, error) {
	return m.confirmFn(ctx, sessionID, userID)
}

func (m *mockBookingStore) Release(ctx context.Context, sessionID string, userID string) error {
	return m.releaseFn(ctx, sessionID, userID)
}

func newTestMux(store BookingStore) *http.ServeMux {
	mux := http.NewServeMux()
	h := NewHandler(NewService(store))
	mux.HandleFunc("GET /movies/{movieID}/seats", h.ListSeats)
	mux.HandleFunc("POST /movies/{movieID}/seats/{seatID}/hold", h.HoldSeat)
	mux.HandleFunc("PUT /sessions/{sessionID}/confirm", h.ConfirmSession)
	mux.HandleFunc("DELETE /sessions/{sessionID}", h.ReleaseSession)
	return mux
}

func TestHoldSeat_SuccessAndJSONTags(t *testing.T) {
	expires := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	store := &mockBookingStore{
		bookFn: func(b Booking) (Booking, error) {
			return Booking{
				ID:        "sess-123",
				MovieID:   b.MovieID,
				SeatID:    b.SeatID,
				UserID:    b.UserID,
				Status:    "held",
				ExpiresAt: expires,
			}, nil
		},
	}
	mux := newTestMux(store)

	req := httptest.NewRequest(http.MethodPost, "/movies/inception/seats/A1/hold", bytes.NewBufferString(`{"user_id":"u1"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body["movie_id"] != "inception" {
		t.Errorf("expected movie_id=inception, got %q", body["movie_id"])
	}
	if body["session_id"] != "sess-123" {
		t.Errorf("expected session_id=sess-123, got %q", body["session_id"])
	}
	if body["seat_id"] != "A1" {
		t.Errorf("expected seat_id=A1, got %q", body["seat_id"])
	}
}

func TestHandler_ErrorStatusCodes(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		store      *mockBookingStore
		wantStatus int
	}{
		{
			name:       "hold missing user_id",
			method:     http.MethodPost,
			path:       "/movies/inception/seats/A1/hold",
			body:       `{}`,
			store:      &mockBookingStore{},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:   "hold conflict",
			method: http.MethodPost,
			path:   "/movies/inception/seats/A1/hold",
			body:   `{"user_id":"u1"}`,
			store: &mockBookingStore{
				bookFn: func(Booking) (Booking, error) { return Booking{}, ErrSeatAlreadyBooked },
			},
			wantStatus: http.StatusConflict,
		},
		{
			name:   "confirm unauthorized",
			method: http.MethodPut,
			path:   "/sessions/sess-1/confirm",
			body:   `{"user_id":"u2"}`,
			store: &mockBookingStore{
				confirmFn: func(context.Context, string, string) (Booking, error) {
					return Booking{}, ErrUnauthorized
				},
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:   "confirm not found",
			method: http.MethodPut,
			path:   "/sessions/sess-1/confirm",
			body:   `{"user_id":"u1"}`,
			store: &mockBookingStore{
				confirmFn: func(context.Context, string, string) (Booking, error) {
					return Booking{}, ErrSessionNotFound
				},
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:   "release already confirmed",
			method: http.MethodDelete,
			path:   "/sessions/sess-1",
			body:   `{"user_id":"u1"}`,
			store: &mockBookingStore{
				releaseFn: func(context.Context, string, string) error {
					return ErrAlreadyConfirmed
				},
			},
			wantStatus: http.StatusConflict,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux := newTestMux(tc.store)
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d: %s", tc.wantStatus, rec.Code, rec.Body.String())
			}

			var errBody map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
				t.Fatalf("expected JSON error body, got %q: %v", rec.Body.String(), err)
			}
			if errBody["error"] == "" {
				t.Errorf("expected non-empty error field in response")
			}
		})
	}
}
