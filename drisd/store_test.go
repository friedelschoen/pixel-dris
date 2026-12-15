package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestStoreAndHTTP(t *testing.T) {
	s, err := openStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	ctx := context.Background()
	r := Record{"DATEDPASSTIME", "QBUZZ:15002854", "journey", 200, time.Now().Add(time.Hour).UnixMilli(), json.RawMessage(`{"LinePublicNumber":"1"}`)}
	r.Updated = 100
	r.Value = json.RawMessage(`{"LinePublicNumber":"2"}`)
	if err = s.put(ctx, []Record{r}); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	handlers(s, &atomic.Int64{}).ServeHTTP(w, httptest.NewRequest("GET", "/records/DATEDPASSTIME/QBUZZ:15002854", nil))
	var records []Record
	if err = json.Unmarshal(w.Body.Bytes(), &records); err != nil || len(records) != 1 || records[0].Updated != 200 {
		t.Fatal(w.Code, w.Body.String(), err)
	}
	r.Updated = 300
	r.Expires = time.Now().Add(-time.Hour).UnixMilli()
	if err = s.put(ctx, []Record{r}); err != nil {
		t.Fatal(err)
	}
	if err = s.prune(ctx); err != nil {
		t.Fatal(err)
	}
	v, err := s.get(ctx, r.Namespace, r.Key)
	if err != nil || len(v) != 0 {
		t.Fatal(v, err)
	}
}
