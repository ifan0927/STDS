package server_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/server"
)

// Keep the priced, rentable room but place it under the ended sample property.
type endedPropertyRooms struct{ sampleRooms }

func (endedPropertyRooms) RoomPropertyID(context.Context, string) (string, error) {
	return inactiveID, nil
}

func (r endedPropertyRooms) LockRoomByID(ctx context.Context, id string) (application.Room, error) {
	room, err := r.sampleRooms.LockRoomByID(ctx, id)
	room.PropertyID = inactiveID
	return room, err
}

func endedPropertyLeaseServer(t *testing.T) contractServer {
	t.Helper()
	h, err := server.New(server.Config{
		Logger: slog.New(slog.DiscardHandler), Authenticate: authenticateFromHeader,
		Deps:  usecase.NewDeps(passTx{}, nopAudit{}, newMemKeys(), time.Now),
		Users: newMemUsers(), Facilities: sampleFacilities{}, Parties: sampleParties{},
		Properties: sampleProperties{}, Rooms: endedPropertyRooms{}, Leases: sampleLeases{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return contractServer{handler: h}
}

func wantLeaseRefused(t *testing.T, body []byte) {
	t.Helper()
	var p struct{ OperationRefused bool }
	if err := json.Unmarshal(body, &p); err != nil || !p.OperationRefused {
		t.Errorf("want operationRefused: true, got %s, %v", body, err)
	}
}
