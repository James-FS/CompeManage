package models

import "time"

type Feedback struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	UserID      uint       `gorm:"not null;index" json:"user_id"`
	Kind        string     `gorm:"size:16;not null" json:"kind"`
	Module      string     `gorm:"size:64;not null" json:"module"`
	Location    string     `gorm:"size:255;not null" json:"location"`
	Description string     `gorm:"type:text;not null" json:"description"`
	Images      []string   `gorm:"type:json;serializer:json" json:"images"`
	Status      string     `gorm:"size:16;not null;default:pending" json:"status"`
	Note        string     `gorm:"type:text" json:"note"`
	HandledBy   *uint      `json:"handled_by"`
	HandledAt   *time.Time `json:"handled_at"`
	Revision    uint       `gorm:"not null;default:0" json:"revision"`
	CreateTime  time.Time  `gorm:"autoCreateTime" json:"create_time"`
}
