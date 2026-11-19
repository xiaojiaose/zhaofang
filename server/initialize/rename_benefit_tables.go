package initialize

import (
	"fmt"

	"gorm.io/gorm"
)

// renameBenefitTables runs before AutoMigrate, preserving IDs and contents.
// A previous partially completed rename can be resumed on the next startup.
func renameBenefitTables(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("数据库未初始化")
	}
	tables := []struct {
		previous []string
		current  string
	}{
		{[]string{"entitlement_packages", "benefit_packages"}, "membership_benefit_packages"},
		{[]string{"entitlement_lots", "user_benefit_batches", "membership_user_benefit_batches", "user_memberships_info"}, "membership_user_benefits"},
		{[]string{"entitlement_ledgers", "benefit_records", "membership_benefit_records"}, "membership_user_benefit_records"},
		{[]string{"user_memberships"}, "membership_user_plans"},
	}
	migrator := db.Migrator()
	// Check all conflicts before changing anything. Never choose between two
	// existing tables: either may contain data that cannot safely be discarded.
	sources := make([]string, len(tables))
	for i, table := range tables {
		for _, name := range append(append([]string{}, table.previous...), table.current) {
			if !migrator.HasTable(name) {
				continue
			}
			if sources[i] != "" {
				return fmt.Errorf("权益表 %s 与 %s 同时存在，需核对数据后处理", sources[i], name)
			}
			sources[i] = name
		}
	}
	for i, table := range tables {
		if sources[i] != "" && sources[i] != table.current {
			if err := migrator.RenameTable(sources[i], table.current); err != nil {
				return fmt.Errorf("重命名 %s 为 %s: %w", sources[i], table.current, err)
			}
		}
	}
	return nil
}
