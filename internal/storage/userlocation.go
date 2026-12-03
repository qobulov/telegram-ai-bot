package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// UserLocation is where a user said they are: the point their phone gave,
// how sure it is in metres, and the town, region and country of it.
type UserLocation struct {
	Latitude, Longitude, Accuracy float64
	City, Region, CountryCode     string
	At                            time.Time
}

// SetUserLocation keeps where userID shared they are, now.
func (s *Store) SetUserLocation(ctx context.Context, userID int64, l UserLocation) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (telegram_id, geo_latitude, geo_longitude, geo_accuracy, geo_city, geo_region, geo_country_code, geo_at)
		VALUES ($1, $2::float8, $3::float8, $4::float4, $5, $6, $7, now())
		ON CONFLICT (telegram_id) DO UPDATE SET geo_latitude = EXCLUDED.geo_latitude,
			geo_longitude = EXCLUDED.geo_longitude, geo_accuracy = EXCLUDED.geo_accuracy, geo_city = EXCLUDED.geo_city,
			geo_region = EXCLUDED.geo_region, geo_country_code = EXCLUDED.geo_country_code, geo_at = now()`,
		userID, l.Latitude, l.Longitude, l.Accuracy, l.City, l.Region, l.CountryCode)
	if err != nil {
		return fmt.Errorf("storage: set user location: %w", err)
	}
	return nil
}

// UserLocation is where userID last shared they are; ok is false when
// they never did.
func (s *Store) UserLocation(ctx context.Context, userID int64) (l UserLocation, ok bool, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT geo_latitude, geo_longitude, coalesce(geo_accuracy, 0), geo_city, geo_region, geo_country_code, geo_at
		FROM users WHERE telegram_id = $1 AND geo_at IS NOT NULL AND geo_latitude IS NOT NULL`, userID).
		Scan(&l.Latitude, &l.Longitude, &l.Accuracy, &l.City, &l.Region, &l.CountryCode, &l.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserLocation{}, false, nil
	}
	if err != nil {
		return UserLocation{}, false, fmt.Errorf("storage: user location: %w", err)
	}
	return l, true, nil
}
