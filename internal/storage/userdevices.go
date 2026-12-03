package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// UserDevice is a device a user opened one of the bot's apps on: only what
// is needed to know it, as the owners asked.
type UserDevice struct {
	// Platform is Telegram's: android, ios, tdesktop, macos, weba...
	Platform string
	// Model is the phone's where Android tells it ("Samsung SM-A546E"), or
	// iPhone or iPad.
	Model string
	// OS is the operating system and its version ("Android 14").
	OS         string
	AppVersion string
	TimeZone   string
}

// Empty reports a device nothing is known of.
func (d UserDevice) Empty() bool {
	return d == UserDevice{}
}

// SeeUserDevice records that userID used d now: a row a user, platform and
// model, whose system, Telegram version and time zone are written when they
// change, and last_seen at most once an hour.
func (s *Store) SeeUserDevice(ctx context.Context, userID int64, d UserDevice) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_devices (user_id, platform, model, os, app_version, time_zone)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, platform, model) DO UPDATE
		SET os = EXCLUDED.os, app_version = EXCLUDED.app_version, time_zone = EXCLUDED.time_zone, last_seen = now()
		WHERE user_devices.last_seen < now() - interval '1 hour'
		   OR (user_devices.os, user_devices.app_version, user_devices.time_zone)
		      IS DISTINCT FROM (EXCLUDED.os, EXCLUDED.app_version, EXCLUDED.time_zone)`,
		userID, d.Platform, d.Model, d.OS, d.AppVersion, d.TimeZone)
	if err != nil {
		return fmt.Errorf("storage: record a user's device: %w", err)
	}
	return nil
}

// UserDevice is the device userID last opened one of the bot's apps on
// within 30 days, false when none is known.
func (s *Store) UserDevice(ctx context.Context, userID int64) (UserDevice, bool, error) {
	var d UserDevice
	err := s.pool.QueryRow(ctx, `
		SELECT platform, model, os, app_version, time_zone
		FROM user_devices
		WHERE user_id = $1 AND last_seen > $2
		ORDER BY last_seen DESC
		LIMIT 1`,
		userID, time.Now().Add(-placeFresh)).Scan(&d.Platform, &d.Model, &d.OS, &d.AppVersion, &d.TimeZone)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserDevice{}, false, nil
	}
	if err != nil {
		return UserDevice{}, false, fmt.Errorf("storage: read a user's device: %w", err)
	}
	return d, d.Model != "" || d.OS != "", nil
}
