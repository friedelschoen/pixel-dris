package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

type Rule struct {
	Key       []string
	Timestamp string
	Duration  time.Duration
}

type Table map[string]*string

type Record struct {
	Key     string          `json:"key"`
	Updated int64           `json:"updated"`
	Expires int64           `json:"-"`
	Value   json.RawMessage `json:"value"`
}

func unescapeValue(s string) *string {
	if s == "" || s == `\0` || s == "-" {
		return nil
	}
	s = strings.ReplaceAll(s, `\r`, "\r")
	s = strings.ReplaceAll(s, `\n`, "\n")
	s = strings.ReplaceAll(s, `\i`, `\`)
	s = strings.ReplaceAll(s, `\p`, "|")
	return &s
}

func parseCTX(r io.Reader) (recs []Record, err error) {
	var table string
	var columns []string
	var rule Rule
	s := bufio.NewScanner(r)
	now := time.Now()
	for s.Scan() {
		line := strings.TrimPrefix(strings.TrimSuffix(s.Text(), "\r"), "\ufeff")
		switch {
		case strings.HasPrefix(line, `\T`):
			table = strings.ToUpper(strings.Split(line[2:], "|")[0])
			var ok bool
			rule, ok = rules[table]
			if !ok {
				table = ""
			}
			columns = nil
		case strings.HasPrefix(line, `\L`):
			columns = strings.Split(strings.Trim(line[2:], "|"), "|")
		case line == "" || strings.HasPrefix(line, `\`):
			continue
		case table != "" && len(columns) > 0:
			values := strings.Split(line, "|")
			if len(values) != len(columns) {
				return nil, fmt.Errorf("%s: expected %d fields, got %d", table, len(columns), len(values))
			}
			fields := make(Table, len(columns))
			for i, k := range columns {
				fields[k] = unescapeValue(values[i])
			}
			rec, err := resolveRecord(table, rule, fields, now)
			if err != nil {
				return nil, err
			}
			recs = append(recs, rec)
		}
	}
	return recs, s.Err()
}

func composite(table string, fields Table, names []string) (string, error) {
	var buf strings.Builder
	buf.WriteString(table)
	buf.WriteRune(':')
	for _, n := range names {
		v := fields[n]
		if v == nil {
			return "", fmt.Errorf("missing identity field %s", n)
		}
		buf.WriteString(url.QueryEscape(*v))
		buf.WriteRune(':')
	}
	return buf.String(), nil
}

func resolveRecord(table string, rule Rule, fields Table, now time.Time) (Record, error) {
	key, err := composite(table, fields, rule.Key)
	if err != nil {
		return Record{}, err
	}
	stamp := now
	if rule.Timestamp != "" {
		stamp, err = time.Parse(time.RFC3339Nano, *fields[rule.Timestamp])
		if err != nil {
			return Record{}, err
		}
	}
	value, err := json.Marshal(fields)
	if err != nil {
		return Record{}, err
	}
	return Record{key, stamp.UnixMilli(), now.Add(rule.Duration).UnixMilli(), value}, nil
}
