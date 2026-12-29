package db

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RenameIndex preserves an existing index before AutoMigrate sees the new name.
func RenameIndex(conn *gorm.DB, table, oldName, newName string) error {
	m := conn.Migrator()
	if !m.HasIndex(table, oldName) {
		return nil
	}
	if m.HasIndex(table, newName) {
		return fmt.Errorf("%s has both %s and %s", table, oldName, newName)
	}
	var err error
	if conn.Dialector.Name() == "mysql" {
		err = conn.Exec("ALTER TABLE ? RENAME INDEX ? TO ?", clause.Table{Name: table},
			clause.Column{Name: oldName}, clause.Column{Name: newName}).Error
	} else {
		// The SQLite driver drops and recreates the index.
		err = conn.Transaction(func(tx *gorm.DB) error {
			return tx.Migrator().RenameIndex(table, oldName, newName)
		})
	}
	if err != nil {
		return fmt.Errorf("rename index %s.%s to %s: %w", table, oldName, newName, err)
	}
	return nil
}
