package events

import (
	"fmt"

	"go.laravel.com/broadcast"
)

// DocumentStatusChanged tells the owner's open pages that a status was saved.
// The JSON tags are the broadcast payload, so keep document data out of it.
type DocumentStatusChanged struct {
	DocumentID int64  `json:"id"`
	UserID     int64  `json:"-"`
	Status     string `json:"status"`
}

// BroadcastOn makes the event broadcastable. Go interfaces are satisfied
// implicitly: having this method is enough, there is nothing to declare.
func (e DocumentStatusChanged) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{DocumentsChannel(e.UserID)}
}

// DocumentsChannel is the private channel authorized in routes/channels.go.
func DocumentsChannel(userID int64) broadcast.Channel {
	return broadcast.Private(fmt.Sprintf("users.%d.documents", userID))
}
