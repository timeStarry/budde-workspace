package realtime

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
)

const (
	NotifyChannel       = "budde_realtime"
	MaxSubscribers      = 16
	SubscriberQueueSize = 64
)

// Event represents a persisted workspace realtime event matching api/openapi.yaml.
type Event struct {
	EventSeq       int64           `json:"event_seq"`
	EventID        string          `json:"event_id"`
	EventType      string          `json:"event_type"`
	SpaceID        *string         `json:"space_id"`
	OriginClientID string          `json:"origin_client_id"`
	ActorType      string          `json:"actor_type,omitempty"`
	Payload        json.RawMessage `json:"payload"`
	OccurredAt     time.Time       `json:"occurred_at,omitempty"`
}

// Broker persists workspace events in PostgreSQL and fans them out to SSE subscribers
// via a dedicated non-pooled LISTEN connection.
type Broker struct {
	pool   *pgxpool.Pool
	dsn    string
	logger *slog.Logger

	mu          sync.RWMutex
	subscribers map[uint64]chan Event
	nextSubID   uint64
	lastSeq     int64
}

// NewBroker constructs a Broker backed by pool and a dedicated LISTEN DSN.
func NewBroker(pool *pgxpool.Pool, dsn string, logger *slog.Logger) *Broker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Broker{
		pool:        pool,
		dsn:         dsn,
		logger:      logger,
		subscribers: make(map[uint64]chan Event),
	}
}

// PublishTx inserts a workspace event inside tx and emits pg_notify('budde_realtime').
func (b *Broker) PublishTx(ctx context.Context, tx pgx.Tx, eventType string, spaceID *string, originClientID, actorType string, payload any) (int64, error) {
	if actorType == "" {
		actorType = "owner"
	}
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("marshal realtime payload: %w", err)
	}
	eventID := id.NewULID()
	var seq int64
	err = tx.QueryRow(ctx, `
		INSERT INTO workspace_events (event_id, event_type, space_id, origin_client_id, actor_type, payload)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING event_seq
	`, eventID, eventType, spaceID, originClientID, actorType, rawPayload).Scan(&seq)
	if err != nil {
		return 0, fmt.Errorf("insert workspace_event: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, NotifyChannel, fmt.Sprintf("%d", seq)); err != nil {
		return 0, fmt.Errorf("notify workspace_event: %w", err)
	}
	return seq, nil
}

// RunListenLoop maintains a dedicated non-pooled LISTEN connection until ctx is cancelled.
func (b *Broker) RunListenLoop(ctx context.Context) {
	// Seed cursor from current max event_seq so we only push newly committed events.
	var maxSeq int64
	_ = b.pool.QueryRow(ctx, `SELECT COALESCE(MAX(event_seq), 0) FROM workspace_events`).Scan(&maxSeq)
	b.mu.Lock()
	if maxSeq > b.lastSeq {
		b.lastSeq = maxSeq
	}
	b.mu.Unlock()

	backoff := 250 * time.Millisecond
	for {
		if ctx.Err() != nil {
			return
		}
		err := b.listenOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		b.logger.Warn("realtime listen loop disconnected; retrying", "err", err, "backoff", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 5*time.Second {
			backoff *= 2
		}
	}
}

func (b *Broker) listenOnce(ctx context.Context) error {
	conn, err := postgres.NewListenConn(ctx, b.dsn)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())

	if _, err := conn.Exec(ctx, "LISTEN "+NotifyChannel); err != nil {
		return err
	}
	// Drain any events committed between reconnect attempts.
	_ = b.drainNewEvents(ctx)

	for {
		if _, err := conn.WaitForNotification(ctx); err != nil {
			return err
		}
		if err := b.drainNewEvents(ctx); err != nil {
			b.logger.Warn("failed draining workspace_events", "err", err)
		}
	}
}

func (b *Broker) drainNewEvents(ctx context.Context) error {
	b.mu.RLock()
	since := b.lastSeq
	b.mu.RUnlock()

	rows, err := b.pool.Query(ctx, `
		SELECT event_seq, event_id, event_type, space_id, origin_client_id, actor_type, payload, occurred_at
		FROM workspace_events
		WHERE event_seq > $1
		ORDER BY event_seq ASC
		LIMIT 500
	`, since)
	if err != nil {
		return err
	}
	defer rows.Close()

	var batch []Event
	for rows.Next() {
		var evt Event
		if err := rows.Scan(&evt.EventSeq, &evt.EventID, &evt.EventType, &evt.SpaceID, &evt.OriginClientID, &evt.ActorType, &evt.Payload, &evt.OccurredAt); err != nil {
			return err
		}
		batch = append(batch, evt)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(batch) == 0 {
		return nil
	}

	b.mu.Lock()
	for _, evt := range batch {
		if evt.EventSeq > b.lastSeq {
			b.lastSeq = evt.EventSeq
		}
		for _, ch := range b.subscribers {
			select {
			case ch <- evt:
			default:
				// Slow subscriber drops live frame; client reconnects using Last-Event-ID.
			}
		}
	}
	b.mu.Unlock()
	return nil
}

// Subscribe registers an SSE subscriber channel up to MaxSubscribers.
func (b *Broker) Subscribe() (<-chan Event, func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.subscribers) >= MaxSubscribers {
		return nil, nil, errs.New(errs.ErrRateLimited, "too many concurrent realtime stream connections")
	}
	b.nextSubID++
	subID := b.nextSubID
	ch := make(chan Event, SubscriberQueueSize)
	b.subscribers[subID] = ch
	unsub := func() {
		b.mu.Lock()
		if existing, ok := b.subscribers[subID]; ok {
			delete(b.subscribers, subID)
			close(existing)
		}
		b.mu.Unlock()
	}
	return ch, unsub, nil
}

// CatchUp replays events strictly after lastEventSeq, or sets fullResync=true if the cursor
// fell behind the retained window.
func (b *Broker) CatchUp(ctx context.Context, lastEventSeq int64) (events []Event, fullResync bool, err error) {
	var minSeq int64
	if err := b.pool.QueryRow(ctx, `SELECT COALESCE(MIN(event_seq), 0) FROM workspace_events`).Scan(&minSeq); err != nil {
		return nil, false, err
	}
	if minSeq > 0 && lastEventSeq < minSeq-1 {
		return nil, true, nil
	}
	rows, err := b.pool.Query(ctx, `
		SELECT event_seq, event_id, event_type, space_id, origin_client_id, actor_type, payload, occurred_at
		FROM workspace_events
		WHERE event_seq > $1
		ORDER BY event_seq ASC
		LIMIT 500
	`, lastEventSeq)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var evt Event
		if err := rows.Scan(&evt.EventSeq, &evt.EventID, &evt.EventType, &evt.SpaceID, &evt.OriginClientID, &evt.ActorType, &evt.Payload, &evt.OccurredAt); err != nil {
			return nil, false, err
		}
		events = append(events, evt)
	}
	return events, false, rows.Err()
}
