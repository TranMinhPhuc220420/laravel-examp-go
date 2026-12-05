package feature_test

import (
	"fmt"
	"net/url"
	"reflect"
	"testing"

	"go.laravel.com/broadcast"
	"go.laravel.com/broadcasttest"
	"go.laravel.com/event"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/events"
	"app/models"
	"app/tests"
)

// reverbClient uses dummy credentials: only the reverb connection can sign
// private subscriptions, and signing needs no running server.
func reverbClient(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{
		"BROADCAST_CONNECTION": "reverb",
		"REVERB_APP_ID":        "test-app",
		"REVERB_APP_KEY":       "test-key",
		"REVERB_APP_SECRET":    "test-secret",
	}))
}

func subscribe(client *laraveltest.Client, channel string) *webtest.Response {
	return client.Post("/broadcasting/auth", url.Values{"socket_id": {"123.456"}, "channel_name": {channel}})
}

func TestUsersCanOnlySubscribeToTheirOwnDocumentsChannel(t *testing.T) {
	client := reverbClient(t)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	own := fmt.Sprintf("private-users.%d.documents", owner.ID)

	subscribe(client, own).AssertForbidden()
	subscribe(client.ActingAs(&owner), own).AssertOK()
	subscribe(client.ActingAs(&other), own).AssertForbidden()
	subscribe(client.ActingAs(&owner), "private-users.abc.documents").AssertForbidden()
	subscribe(client.ActingAs(&owner), "private-example-channel").AssertForbidden()
}

func TestTheStatusEventCarriesOnlyIdAndStatus(t *testing.T) {
	client := tests.New(t)
	broadcasts := broadcasttest.New(client)

	err := event.Dispatch(client.Context(), events.DocumentStatusChanged{DocumentID: 3, UserID: 7, Status: models.StatusDone})
	if err != nil {
		t.Fatalf("unexpected dispatch error: %v", err)
	}

	broadcasts.AssertBroadcasted(func(_ events.DocumentStatusChanged, b broadcasttest.Broadcast) bool {
		return len(b.Channels) == 1 && b.Channels[0] == broadcast.Private("users.7.documents") &&
			reflect.DeepEqual(b.Payload(), map[string]any{"id": 3.0, "status": "done"})
	})
}
