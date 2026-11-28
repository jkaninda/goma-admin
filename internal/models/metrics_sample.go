package models

import "time"

// MetricsSample is one scrape of a gateway's cumulative counters. Rates are
// computed between consecutive samples; a counter that goes down marks a
// gateway restart.
type MetricsSample struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	InstanceID       uint      `gorm:"index:idx_metrics_samples_instance_at,priority:1;not null" json:"instanceId"`
	At               time.Time `gorm:"index:idx_metrics_samples_instance_at,priority:2;not null" json:"at"`
	Requests         float64   `json:"requests"`
	Errors           float64   `json:"errors"`
	LatencySum       float64   `json:"latencySum"`
	LatencyCount     float64   `json:"latencyCount"`
	RequestBytes     float64   `json:"requestBytes"`
	ResponseBytes    float64   `json:"responseBytes"`
	RealtimeVisitors float64   `json:"realtimeVisitors"`
	UptimeSeconds    float64   `json:"uptimeSeconds"`
}

func (MetricsSample) TableName() string { return "metrics_samples" }
