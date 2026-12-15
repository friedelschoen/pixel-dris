package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseResolve(t *testing.T) {
	input := "\\T|DATEDPASSTIME\n\\L|DataOwnerCode|TimingPointCode|JourneyNumber|LastUpdateTimeStamp\nQBUZZ|15002854|6041|2026-12-12T17:46:49+01:00\n"
	rules := map[string]Rule{
		"DATEPASSTIME": Rule{Key: []string{"DataOwnerCode", "TimingPointCode"}, ID: []string{"JourneyNumber"}, Timestamp: "LastUpdateTimeStamp", Duration: time.Hour},
	}
	n := 0
	recs, err := parseCTX(strings.NewReader(input), rules)
	if len(recs) != 1 || recs[0].Key != "QBUZZ:15002854" || recs[0].ID != "6041" {
		t.Fatal(recs)
	}
	if err != nil || n != 1 {
		t.Fatal(err, n)
	}
}

func TestMissingIdentity(t *testing.T) {
	nilstr := `\0`
	if _, err := composite(Table{"a": &nilstr}, []string{"a"}); err == nil {
		t.Fatal("accepted missing identity")
	}
}
