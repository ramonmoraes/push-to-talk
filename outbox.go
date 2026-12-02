package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const (
	databaseFileName              = "push-to-talk.sqlite"
	waitForALockedDatabaseMs      = 5000
	deliveryIDTimeLayout          = "20060102T150405.000"
	databaseFileReadableOnlyByYou = 0o600
)

type DeliveryState string

const (
	DeliveryRetrying DeliveryState = "retrying"
	DeliveryHeld     DeliveryState = "held"
	DeliverySent     DeliveryState = "sent"
)

var schemaMigrationsInOrder = []string{
	`CREATE TABLE webhook_deliveries (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		delivery_id     TEXT    NOT NULL UNIQUE,
		run             INTEGER NOT NULL DEFAULT 0,
		text            TEXT    NOT NULL,
		language        TEXT    NOT NULL DEFAULT '',
		model           TEXT    NOT NULL DEFAULT '',
		audio_seconds   REAL    NOT NULL DEFAULT 0,
		recorded_at     TEXT    NOT NULL,
		state           TEXT    NOT NULL CHECK (state IN ('retrying', 'held', 'sent')),
		attempts        INTEGER NOT NULL DEFAULT 0,
		last_error      TEXT    NOT NULL DEFAULT '',
		last_status     INTEGER NOT NULL DEFAULT 0,
		next_attempt_ms INTEGER,
		created_ms      INTEGER NOT NULL,
		updated_ms      INTEGER NOT NULL,
		sent_ms         INTEGER
	);
	CREATE INDEX webhook_deliveries_due ON webhook_deliveries (state, next_attempt_ms);`,
}

type Delivery struct {
	ID            int64          `json:"id"`
	DeliveryID    string         `json:"deliveryId"`
	Run           int64          `json:"run"`
	Message       WebhookMessage `json:"message"`
	State         DeliveryState  `json:"state"`
	Attempts      int            `json:"attempts"`
	LastError     string         `json:"lastError"`
	LastStatus    int            `json:"lastStatus"`
	NextAttemptMs int64          `json:"nextAttemptMs"`
	CreatedMs     int64          `json:"createdMs"`
	SentMs        int64          `json:"sentMs"`
}

type OutboxCounts struct {
	Retrying int `json:"retrying"`
	Held     int `json:"held"`
	Sent     int `json:"sent"`
}

func (c OutboxCounts) waiting() int { return c.Retrying + c.Held }

type outbox struct {
	db  *sql.DB
	now func() time.Time
}

func databasePath() string { return filepath.Join(filepath.Dir(settingsPath()), databaseFileName) }

func openOutbox(path string) (*outbox, error) {
	if err := os.MkdirAll(filepath.Dir(path), settingsDirPermissions); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?_pragma=busy_timeout(%d)&_pragma=foreign_keys(1)", path, waitForALockedDatabaseMs))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("database %s: %w", path, err)
	}
	if err := os.Chmod(path, databaseFileReadableOnlyByYou); err != nil {
		db.Close()
		return nil, err
	}
	return &outbox{db: db, now: time.Now}, nil
}

func migrate(db *sql.DB) error {
	var applied int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&applied); err != nil {
		return err
	}
	for version := applied; version < len(schemaMigrationsInOrder); version++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(schemaMigrationsInOrder[version]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", version+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, version+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func (o *outbox) Close() error { return o.db.Close() }

func (o *outbox) nowMs() int64 { return o.now().UnixMilli() }

func newDeliveryID(recordedAt time.Time, run int64) string {
	return fmt.Sprintf("%s-run%d", recordedAt.UTC().Format(deliveryIDTimeLayout), run)
}

func (o *outbox) Enqueue(run int64, message WebhookMessage, recordedAt time.Time) (Delivery, error) {
	now := o.nowMs()
	deliveryID := newDeliveryID(recordedAt, run)
	result, err := o.db.Exec(`INSERT INTO webhook_deliveries
		(delivery_id, run, text, language, model, audio_seconds, recorded_at, state, next_attempt_ms, created_ms, updated_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		deliveryID, run, message.Text, message.Language, message.Model, message.AudioSeconds, message.RecordedAt, DeliveryRetrying, now, now, now)
	if err != nil {
		return Delivery{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Delivery{}, err
	}
	return o.Get(id)
}

const deliveryColumns = `id, delivery_id, run, text, language, model, audio_seconds, recorded_at, state,
	attempts, last_error, last_status, COALESCE(next_attempt_ms, 0), created_ms, COALESCE(sent_ms, 0)`

type rowScanner interface{ Scan(dest ...any) error }

func scanDelivery(row rowScanner) (Delivery, error) {
	var d Delivery
	err := row.Scan(&d.ID, &d.DeliveryID, &d.Run, &d.Message.Text, &d.Message.Language, &d.Message.Model, &d.Message.AudioSeconds,
		&d.Message.RecordedAt, &d.State, &d.Attempts, &d.LastError, &d.LastStatus, &d.NextAttemptMs, &d.CreatedMs, &d.SentMs)
	d.Message.ID = d.DeliveryID
	return d, err
}

func (o *outbox) Get(id int64) (Delivery, error) {
	return scanDelivery(o.db.QueryRow(`SELECT `+deliveryColumns+` FROM webhook_deliveries WHERE id = ?`, id))
}

func (o *outbox) queryDeliveries(query string, args ...any) ([]Delivery, error) {
	rows, err := o.db.Query(`SELECT `+deliveryColumns+` FROM webhook_deliveries `+query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	deliveries := []Delivery{}
	for rows.Next() {
		delivery, err := scanDelivery(rows)
		if err != nil {
			return nil, err
		}
		deliveries = append(deliveries, delivery)
	}
	return deliveries, rows.Err()
}

func (o *outbox) OldestDue() (Delivery, bool, error) {
	due, err := o.queryDeliveries(`WHERE state = ? AND next_attempt_ms <= ? ORDER BY id LIMIT 1`, DeliveryRetrying, o.nowMs())
	if err != nil || len(due) == 0 {
		return Delivery{}, false, err
	}
	return due[0], true, nil
}

func (o *outbox) NextAttemptAt() (time.Time, bool, error) {
	var nextMs sql.NullInt64
	err := o.db.QueryRow(`SELECT MIN(next_attempt_ms) FROM webhook_deliveries WHERE state = ?`, DeliveryRetrying).Scan(&nextMs)
	if err != nil || !nextMs.Valid {
		return time.Time{}, false, err
	}
	return time.UnixMilli(nextMs.Int64), true, nil
}

func (o *outbox) Waiting() ([]Delivery, error) {
	return o.queryDeliveries(`WHERE state IN (?, ?) ORDER BY id`, DeliveryRetrying, DeliveryHeld)
}

func (o *outbox) Counts() (OutboxCounts, error) {
	var counts OutboxCounts
	err := o.db.QueryRow(`SELECT
		COALESCE(SUM(state = 'retrying'), 0), COALESCE(SUM(state = 'held'), 0), COALESCE(SUM(state = 'sent'), 0)
		FROM webhook_deliveries`).Scan(&counts.Retrying, &counts.Held, &counts.Sent)
	return counts, err
}

func (o *outbox) MarkSent(id int64, status int) error {
	now := o.nowMs()
	_, err := o.db.Exec(`UPDATE webhook_deliveries
		SET state = ?, attempts = attempts + 1, last_error = '', last_status = ?, next_attempt_ms = NULL, sent_ms = ?, updated_ms = ?
		WHERE id = ?`, DeliverySent, status, now, now, id)
	return err
}

func (o *outbox) MarkFailed(id int64, failure deliveryFailure, nextAttempt time.Time) error {
	var nextAttemptMs any
	state := DeliveryHeld
	if failure.worthRetryingByItself {
		state, nextAttemptMs = DeliveryRetrying, nextAttempt.UnixMilli()
	}
	_, err := o.db.Exec(`UPDATE webhook_deliveries
		SET state = ?, attempts = attempts + 1, last_error = ?, last_status = ?, next_attempt_ms = ?, updated_ms = ?
		WHERE id = ?`, state, failure.summary, failure.status, nextAttemptMs, o.nowMs(), id)
	return err
}

func (o *outbox) RetryNow(id int64) error {
	return o.expectOneRow(o.db.Exec(`UPDATE webhook_deliveries SET state = ?, next_attempt_ms = ?, updated_ms = ?
		WHERE id = ? AND state IN (?, ?)`, DeliveryRetrying, o.nowMs(), o.nowMs(), id, DeliveryRetrying, DeliveryHeld))
}

func (o *outbox) RetryAllWaiting() (int64, error) {
	return rowsAffected(o.db.Exec(`UPDATE webhook_deliveries SET state = ?, next_attempt_ms = ?, updated_ms = ?
		WHERE state IN (?, ?)`, DeliveryRetrying, o.nowMs(), o.nowMs(), DeliveryRetrying, DeliveryHeld))
}

func (o *outbox) RetryHeld() (int64, error) {
	return rowsAffected(o.db.Exec(`UPDATE webhook_deliveries SET state = ?, next_attempt_ms = ?, updated_ms = ?
		WHERE state = ?`, DeliveryRetrying, o.nowMs(), o.nowMs(), DeliveryHeld))
}

func (o *outbox) Discard(id int64) error {
	return o.expectOneRow(o.db.Exec(`DELETE FROM webhook_deliveries WHERE id = ? AND state != ?`, id, DeliverySent))
}

func (o *outbox) DiscardAllWaiting() (int64, error) {
	return rowsAffected(o.db.Exec(`DELETE FROM webhook_deliveries WHERE state IN (?, ?)`, DeliveryRetrying, DeliveryHeld))
}

func (o *outbox) ClearSent() (int64, error) {
	return rowsAffected(o.db.Exec(`DELETE FROM webhook_deliveries WHERE state = ?`, DeliverySent))
}

var errDeliveryNotWaiting = errors.New("that dictation is no longer waiting in the outbox")

func (o *outbox) expectOneRow(result sql.Result, err error) error {
	changed, err := rowsAffected(result, err)
	if err == nil && changed == 0 {
		return errDeliveryNotWaiting
	}
	return err
}

func rowsAffected(result sql.Result, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
