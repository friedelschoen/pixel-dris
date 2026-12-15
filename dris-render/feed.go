package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Departure struct {
	Line, Destination string
	Planned, Expected time.Time
	FG, BG            color.RGBA
	Realtime          bool
}
type Feed struct {
	Rows         []Departure
	Ready, Stale bool
	Client       *http.Client
	Base         string
	Stops        []string
	TZ           *time.Location
}

func text(record map[string]any, key string) string {
	if record[key] == nil {
		return ""
	}
	return fmt.Sprint(record[key])
}
func truth(value string) bool {
	switch strings.ToUpper(value) {
	case "TRUE", "1", "YES":
		return true
	}
	return false
}
func oneOf(value string, values ...string) bool {
	for _, candidate := range values {
		if value == candidate {
			return true
		}
	}
	return false
}

func serviceTime(date, value string, tz *time.Location) (time.Time, error) {
	if parsedTime, err := time.Parse(time.RFC3339, value); err == nil {
		return parsedTime, nil
	}
	serviceDate, err := time.ParseInLocation("2006-01-02", date, tz)
	if err != nil {
		return serviceDate, err
	}
	parts := strings.Split(value, ":")
	if len(parts) != 3 {
		return serviceDate, fmt.Errorf("invalid time %q", value)
	}
	hours, err := strconv.Atoi(parts[0])
	if err != nil {
		return serviceDate, err
	}
	minutes, err := strconv.Atoi(parts[1])
	if err != nil {
		return serviceDate, err
	}
	seconds, err := strconv.ParseFloat(parts[2], 64)
	if err != nil || hours < 0 || hours > 72 || minutes < 0 || minutes > 59 || seconds < 0 || seconds >= 60 {
		return serviceDate, fmt.Errorf("invalid time %q", value)
	}
	return time.Date(serviceDate.Year(), serviceDate.Month(), serviceDate.Day(), hours, minutes, int(seconds), int((seconds-float64(int(seconds)))*1e9), tz), nil
}

func rgb(value string, fallback color.RGBA) color.RGBA {
	value = strings.TrimPrefix(value, "#")
	if len(value) != 6 {
		return fallback
	}
	candidate, err := strconv.ParseUint(value, 16, 24)
	if err != nil {
		return fallback
	}
	return color.RGBA{uint8(candidate >> 16), uint8(candidate >> 8), uint8(candidate), 255}
}

func departure(record map[string]any, tz *time.Location) (Departure, bool) {
	get := func(key string) string { return text(record, key) }
	status := get("TripStopStatus")
	if oneOf(status, "PASSED", "CANCEL", "CANCELLED", "DEPARTED") || oneOf(get("VejoTripStatusType"), "CANCEL", "CANCELLED", "COMPLETED") || get("JourneyStopType") == "LAST" || oneOf(strings.ToUpper(get("GetIn")), "0", "FALSE") || truth(get("CancelledJourney")) || truth(get("CancelledCall")) {
		return Departure{}, false
	}
	planned, err := serviceTime(get("OperationDate"), get("TargetDepartureTime"), tz)
	if err != nil {
		return Departure{}, false
	}
	expected, err := serviceTime(get("OperationDate"), get("ExpectedDepartureTime"), tz)
	if err != nil {
		expected = planned
	}
	bg := rgb(get("LineDestColor"), rgb("222222", black))
	fg := white
	if .299*float64(bg.R)+.587*float64(bg.G)+.114*float64(bg.B) > 145 {
		fg = black
	}
	fg = rgb(get("LineDestTextColor"), fg)
	line, dest := get("LinePublicNumber"), get("DestinationName")
	if line == "" {
		line = "?"
	}
	if dest == "" {
		dest = "?"
	}
	return Departure{line, dest, planned, expected, fg, bg, status != "PLANNED" && !truth(get("PredictionInaccurate"))}, true
}

func (feed *Feed) get(ctx context.Context, path string, out any) error {
	request, err := http.NewRequestWithContext(ctx, "GET", feed.Base+path, nil)
	if err != nil {
		return err
	}
	resp, err := feed.Client.Do(request)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: %s", path, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (feed *Feed) Refresh(ctx context.Context) error {
	feed.Stale = true
	keys := make([]string, len(feed.Stops))
	for index, key := range feed.Stops {
		keys[index] = url.PathEscape(key)
	}
	var records []struct {
		Value map[string]any `json:"value"`
	}
	if err := feed.get(ctx, "/datedpasstime/"+strings.Join(keys, ","), &records); err != nil {
		return err
	}
	if records == nil {
		return fmt.Errorf("expected record array")
	}
	rows := []Departure{}
	for _, record := range records {
		if record.Value == nil {
			return fmt.Errorf("missing value object")
		}
		if parsedDeparture, ok := departure(record.Value, feed.TZ); ok {
			rows = append(rows, parsedDeparture)
		}
	}
	feed.Rows = rows
	feed.Ready = true
	var health struct {
		Stale *bool `json:"stale"`
	}
	if err := feed.get(ctx, "/health", &health); err != nil {
		return err
	}
	if health.Stale == nil {
		return fmt.Errorf("missing health.stale")
	}
	feed.Stale = *health.Stale
	return nil
}
func (feed *Feed) Upcoming(now time.Time) []Departure {
	var rows []Departure
	slog.Info("feed", "rows", len(feed.Rows))
	for _, departure := range feed.Rows {
		if !departure.Expected.Before(now.Add(-30*time.Second)) && !departure.Expected.After(now.Add(15*time.Minute)) {
			rows = append(rows, departure)
		}
	}
	slices.SortStableFunc(rows, func(left, right Departure) int {
		return left.Expected.Compare(right.Expected)
	})
	if len(rows) < 8 {
		return rows
	}
	return rows[:8]
}
