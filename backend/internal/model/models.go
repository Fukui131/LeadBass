// Package model maps the private tables managed by goose. Associations are
// represented by their FK columns only, so Create cannot save related rows.
package model

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID uuid.UUID `gorm:"column:id;type:uuid;primaryKey;autoIncrement:false;not null"`
	// API grants only cover id. Do not request RETURNING created_at.
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz;not null;autoCreateTime:false;->"`
}

func (User) TableName() string { return "leadbass.users" }

type Lesson struct {
	ID       int32 `gorm:"column:id;type:integer;primaryKey;autoIncrement:false;not null"`
	IsActive bool  `gorm:"column:is_active;type:boolean;not null;default:true"`
}

func (Lesson) TableName() string { return "leadbass.lessons" }

type LessonProgress struct {
	UserID      uuid.UUID `gorm:"column:user_id;type:uuid;primaryKey;autoIncrement:false;not null"`
	LessonID    int32     `gorm:"column:lesson_id;type:integer;primaryKey;autoIncrement:false;not null"`
	CompletedAt time.Time `gorm:"column:completed_at;type:timestamptz;not null;default:now();->"`
}

func (LessonProgress) TableName() string { return "leadbass.lesson_progress" }

type PracticeMenu struct {
	ID       string `gorm:"column:id;type:text;primaryKey;not null"`
	IsActive bool   `gorm:"column:is_active;type:boolean;not null;default:true"`
}

func (PracticeMenu) TableName() string { return "leadbass.practice_menus" }

type PracticeSession struct {
	UserID          uuid.UUID `gorm:"column:user_id;type:uuid;primaryKey;autoIncrement:false;not null"`
	ID              uuid.UUID `gorm:"column:id;type:uuid;primaryKey;autoIncrement:false;not null"`
	PracticeMenuID  string    `gorm:"column:practice_menu_id;type:text;not null"`
	BPM             int32     `gorm:"column:bpm;type:integer;not null"`
	DurationSeconds int32     `gorm:"column:duration_seconds;type:integer;not null"`
	Status          string    `gorm:"column:status;type:text;not null"`
	StartedAt       time.Time `gorm:"column:started_at;type:timestamptz;not null"`
	EndedAt         time.Time `gorm:"column:ended_at;type:timestamptz;not null"`
	CreatedAt       time.Time `gorm:"column:created_at;type:timestamptz;not null;autoCreateTime:false;default:now();->"`
}

func (PracticeSession) TableName() string { return "leadbass.practice_sessions" }
