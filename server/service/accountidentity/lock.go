package accountidentity

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/model/account"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Lock acquires keys in a stable order. Every account creation or binding
// change must use this within its transaction before checking the other table.
func Lock(tx *gorm.DB, mobile, openid string) error {
	keys := make([]string, 0, 2)
	for _, item := range []struct{ kind, value string }{{"mobile", strings.TrimSpace(mobile)}, {"openid", strings.ToLower(strings.TrimSpace(openid))}} {
		if item.value == "" {
			continue
		}
		sum := sha256.Sum256([]byte(item.kind + ":" + item.value))
		keys = append(keys, hex.EncodeToString(sum[:]))
	}
	sort.Strings(keys)
	return lockKeys(tx, keys)
}

// LockCompanyName serializes creation of the same company name across instances.
// A separate namespace keeps it independent from account identity keys.
func LockCompanyName(tx *gorm.DB, name string) error {
	sum := sha256.Sum256([]byte("company-name:" + strings.ToLower(strings.TrimSpace(name))))
	return lockKeys(tx, []string{hex.EncodeToString(sum[:])})
}

func lockKeys(tx *gorm.DB, keys []string) error {
	for _, key := range keys {
		row := account.IdentityLock{Key: key}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(&account.IdentityLock{Key: key}).First(&row).Error; err != nil {
			return err
		}
	}
	return nil
}
