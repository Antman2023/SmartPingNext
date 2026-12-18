package http

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"smartping/src/g"
	"strings"
	"time"
)

func decodeMappingData(raw string) (map[string][]g.MapVal, error) {
	return decodeMappingDataContext(context.Background(), raw)
}

func decodeMappingDataContext(ctx context.Context, raw string) (map[string][]g.MapVal, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Pointers distinguish an actual zero measurement from missing or null fields.
	type storedSample struct {
		Name  *string  `json:"name"`
		Value *float64 `json:"value"`
	}
	stored := make(map[string][]storedSample)
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, err
	}
	// Standard JSON decoding cannot be interrupted; skip normalization if the
	// request ended during decoding, and never return a partially copied result.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	normalized := emptyMappingData()
	for carrier := range stored {
		name := strings.TrimPrefix(carrier, "v4:")
		if name == carrier {
			name = strings.TrimPrefix(carrier, "v6:")
		}
		if !g.ValidMappingCarrier(name) {
			continue
		}
		samples := stored[carrier]
		var values []g.MapVal
		for index, sample := range samples {
			if index&255 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			if sample.Name == nil || sample.Value == nil {
				return nil, errors.New("mapping sample is missing a name or value")
			}
			if *sample.Value < 0 {
				return nil, errors.New("mapping sample has a negative delay")
			}
			if index == 0 {
				// Allocate only after the first sample passes cancellation and
				// validation, using the already decoded carrier length.
				values = make([]g.MapVal, len(samples))
			}
			values[index] = g.MapVal{Name: *sample.Name, Value: *sample.Value}
		}
		if len(values) > 0 {
			normalized[carrier] = values
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return normalized, nil
}

var errInvalidMapping = errors.New("invalid mapping data")

// Each key is an indexed minute of node-local time. Walk backwards from
// the current minute, including a sample exactly five minutes old. An
// explicit timestamp must never silently return a different minute.
func readMappingSnapshot(ctx context.Context, db *sql.DB, now time.Time, key string, historical bool) (g.ChinaMp, error) {
	result := g.ChinaMp{Subtext: key, Avgdelay: emptyMappingData()}
	var invalid error
	for age := 0; age <= 5; age++ {
		if age > 0 {
			if historical {
				break
			}
			key = now.Add(-time.Duration(age) * time.Minute).Format("2006-01-02 15:04")
		}
		var raw string
		err := db.QueryRowContext(ctx, "select mapjson from mappinglog where logtime = ?", key).Scan(&raw)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return result, err
		}
		values, err := decodeMappingDataContext(ctx, raw)
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if err != nil {
			invalid = fmt.Errorf("%w at %s: %v", errInvalidMapping, key, err)
			continue
		}
		for _, points := range values {
			if len(points) > 0 {
				result.Subtext = key
				result.Avgdelay = values
				return result, nil
			}
		}
	}
	result.NoRecentData = !historical
	return result, invalid
}
