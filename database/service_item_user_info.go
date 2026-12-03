package database

import (
	"database/sql"
	"errors"
)

// initServiceItemTables creates the storage used by the ServiceItem protocol.
func initServiceItemTables() error {
	_, err := Postgres.Exec(`CREATE TABLE IF NOT EXISTS service_item_user_info (
		pid bigint PRIMARY KEY,
		num_total_entry_ticket bigint NOT NULL DEFAULT 0,
		application_buffer bytea NOT NULL DEFAULT ''::bytea,
		updated_at timestamptz NOT NULL DEFAULT now()
	)`)

	return err
}

// GetServiceItemUserInfo returns the stored ServiceItem user info for a PID.
// found is false when the user has never saved any.
func GetServiceItemUserInfo(pid uint64) (numTotalEntryTicket uint32, applicationBuffer []byte, found bool, err error) {
	var tickets int64

	err = Postgres.QueryRow(`SELECT num_total_entry_ticket, application_buffer FROM service_item_user_info WHERE pid=$1`, int64(pid)).Scan(&tickets, &applicationBuffer)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, false, nil
	}

	if err != nil {
		return 0, nil, false, err
	}

	return uint32(tickets), applicationBuffer, true, nil
}

// SaveServiceItemUserInfo upserts the ServiceItem user info for a PID.
func SaveServiceItemUserInfo(pid uint64, numTotalEntryTicket uint32, applicationBuffer []byte) error {
	if applicationBuffer == nil {
		applicationBuffer = []byte{}
	}

	_, err := Postgres.Exec(`INSERT INTO service_item_user_info (pid, num_total_entry_ticket, application_buffer, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (pid) DO UPDATE SET
			num_total_entry_ticket = EXCLUDED.num_total_entry_ticket,
			application_buffer = EXCLUDED.application_buffer,
			updated_at = now()`, int64(pid), int64(numTotalEntryTicket), applicationBuffer)

	return err
}
