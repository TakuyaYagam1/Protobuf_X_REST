package domain

import (
	"time"

	"github.com/google/uuid"
)

type UserAction string

const (
	UserActionCreated UserAction = "created"
	UserActionUpdated UserAction = "updated"
	UserActionDeleted UserAction = "deleted"
)

type Change struct {
	Old any `json:"old"`
	New any `json:"new"`
}

type UserChangelog struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Action    UserAction
	Changes   map[string]Change
	CreatedAt time.Time
}
