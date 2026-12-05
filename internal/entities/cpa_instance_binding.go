package entities

import "time"

// CPAInstanceBindingSingletonID is the only row id: one database belongs to one CPA instance.
const CPAInstanceBindingSingletonID = 1

// CPAInstanceBinding records the CPA server ID (CPA >= v8.1.0) whose usage and
// metadata this database holds, so data from another instance is refused.
type CPAInstanceBinding struct {
	ID       uint      `gorm:"primaryKey"`
	ServerID string    `gorm:"not null"`
	BoundAt  time.Time `gorm:"not null"`
}

func (CPAInstanceBinding) TableName() string {
	return "cpa_instance_bindings"
}
