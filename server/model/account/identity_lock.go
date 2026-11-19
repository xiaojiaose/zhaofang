package account

// IdentityLock serializes writes to the same phone number or WeChat ID across
// the two account tables. The primary key is a hash, not personal data.
type IdentityLock struct {
	Key string `gorm:"primaryKey;size:64"`
}

func (IdentityLock) TableName() string { return "account_identity_locks" }
