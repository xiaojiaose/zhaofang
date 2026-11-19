package house

import "time"

// InviteImage records an image uploaded through one particular invitation.
type InviteImage struct {
	ID        uint      `gorm:"primarykey" json:"-"`
	CreatedAt time.Time `json:"-"`
	InviteID  uint      `gorm:"index;not null" json:"-"`
	URL       string    `gorm:"size:1024;not null" json:"-"`
}
