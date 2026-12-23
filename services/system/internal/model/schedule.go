package model

import "time"

type Schedule struct {
	ID         uint64 `gorm:"primaryKey"`
	Name       string
	Kind       string
	Cron       string
	Misfire    string
	Enabled    bool
	Builtin    bool
	NextRunAt  *time.Time
	LastTaskID uint64
	LastStatus string `gorm:"->;-:migration"`
	Revision   uint64
	RetryAfter *time.Time
	LastError  string
}
