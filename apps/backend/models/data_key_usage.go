package models

import (
	"uuid"

	"go.laravel.com/date"
)

// DataKeyUsage has a composite key (key_id, day), so it is no model: read and
// write it with db.Table(DataKeyUsage{}.TableName()) or SQL.
//
// DataKeyUsage is a row of app.data_key_usage.
type DataKeyUsage struct {
	KeyID    uuid.UUID `json:"keyId" db:"key_id"`
	Day      date.Date `json:"day" db:"day"`
	Requests int32     `json:"requests" db:"requests,default"`
	Rows     int32     `json:"rows" db:"rows,default"`
}

func (DataKeyUsage) TableName() string { return "app.data_key_usage" }
