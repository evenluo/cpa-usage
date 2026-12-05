package repository

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"cpa-usage/internal/config"
	"cpa-usage/internal/cpa"
)

func TestCPAInstanceBindingStoreRoundTripsSingleBinding(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "binding.db")})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	store := NewCPAInstanceBindingStore(db)
	ctx := context.Background()

	if _, found, err := store.LoadCPAInstanceBinding(ctx); err != nil || found {
		t.Fatalf("fresh database must have no binding, found=%v err=%v", found, err)
	}
	first := cpa.InstanceBinding{ServerID: "20fb88e4-73ab-44db-b5b5-4e7120ba3368", BoundAt: time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)}
	if err := store.SaveCPAInstanceBinding(ctx, first); err != nil {
		t.Fatalf("save binding: %v", err)
	}
	second := cpa.InstanceBinding{ServerID: "7d1c1f8a-1111-4c2b-9a77-5a6b7c8d9e0f", BoundAt: first.BoundAt.Add(time.Hour)}
	if err := store.SaveCPAInstanceBinding(ctx, second); err != nil {
		t.Fatalf("rebind: %v", err)
	}
	got, found, err := store.LoadCPAInstanceBinding(ctx)
	if err != nil || !found || got.ServerID != second.ServerID || !got.BoundAt.Equal(second.BoundAt) {
		t.Fatalf("unexpected binding %#v found=%v err=%v", got, found, err)
	}
	var rows int64
	if err := db.Table("cpa_instance_bindings").Count(&rows).Error; err != nil || rows != 1 {
		t.Fatalf("expected exactly one binding row, got %d err=%v", rows, err)
	}
}
