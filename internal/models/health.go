package models

type HealthStatus struct {
	Healthy  bool   `json:"-"`
	Status   string `json:"status"`
	Redis    string `json:"redis"`
	Postgres string `json:"postgres"`
}
