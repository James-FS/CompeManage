package models

// SubmissionWindow stores UTC epoch seconds for each independently configured workflow.
type SubmissionWindow struct {
	Business string `gorm:"primaryKey;size:64" json:"-"`
	Start    int64  `gorm:"not null" json:"start"`
	End      int64  `gorm:"not null" json:"end"`
}

func (w SubmissionWindow) Status(now int64) string {
	switch {
	case w.Business == "":
		return "unrestricted"
	case now < w.Start:
		return "upcoming"
	case now >= w.End:
		return "closed"
	default:
		return "open"
	}
}
