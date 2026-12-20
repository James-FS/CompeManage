package models

// SubmissionWindow stores UTC epoch seconds for each independently configured workflow.
type SubmissionWindow struct {
	Business string `gorm:"primaryKey;size:64" json:"-"`
	Start    int64  `gorm:"not null" json:"start"`
	End      int64  `gorm:"not null" json:"end"`
}

// No row means open. A zero-length interval stays closed. Preserve legacy
// schedules until an administrator explicitly saves the switch.
func (w SubmissionWindow) IsOpen(now int64) bool {
	return w.Business == "" || (w.Start <= now && now < w.End)
}
