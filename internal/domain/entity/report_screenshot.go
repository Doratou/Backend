package entity

type ReportScreenshot struct {
	ReportID  int64 `gorm:"primaryKey"`
	MIMEType  string
	Content   []byte
	SizeBytes int64 `gorm:"->"`
}

func (ReportScreenshot) TableName() string { return "admin_report_screenshots" }
