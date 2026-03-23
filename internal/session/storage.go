package session

import (
	tdsession "github.com/gotd/td/session"
)

func newMemoryStorage() *tdsession.StorageMemory {
	return &tdsession.StorageMemory{}
}
