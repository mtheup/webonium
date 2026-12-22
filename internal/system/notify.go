package system

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

const maxNotifications = 50

// Notification is shown to the user by the shell.
type Notification struct {
	ID    string    `json:"id"`
	AppID string    `json:"appId"`
	Title string    `json:"title"`
	Body  string    `json:"body,omitempty"`
	Time  time.Time `json:"time"`
}

// Notifications is the in-memory notification center.
type Notifications struct {
	mu    sync.Mutex
	items []Notification
}

func NewNotifications() *Notifications { return &Notifications{} }

func (n *Notifications) Add(appID, title, body string) (Notification, error) {
	title, body = strings.TrimSpace(title), strings.TrimSpace(body)
	if title == "" || len([]rune(title)) > 120 || len([]rune(body)) > 500 {
		return Notification{}, fmt.Errorf("%w: a title (up to 120 characters) is required and the text may have up to 500", ErrInvalid)
	}
	b := make([]byte, 8)
	rand.Read(b)
	item := Notification{ID: hex.EncodeToString(b), AppID: appID, Title: title, Body: body, Time: time.Now().UTC()}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.items = append(n.items, item)
	if len(n.items) > maxNotifications {
		n.items = n.items[len(n.items)-maxNotifications:]
	}
	return item, nil
}

// List returns notifications, newest first.
func (n *Notifications) List() []Notification {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]Notification, len(n.items))
	for i, it := range n.items {
		out[len(n.items)-1-i] = it
	}
	return out
}

// Dismiss removes one notification, or all of them when id is empty.
func (n *Notifications) Dismiss(id string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if id == "" {
		n.items = nil
		return
	}
	for i, it := range n.items {
		if it.ID == id {
			n.items = append(n.items[:i], n.items[i+1:]...)
			return
		}
	}
}
