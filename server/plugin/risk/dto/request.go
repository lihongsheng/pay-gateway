package dto

type Toggle struct {
	ID      uint  `json:"id" binding:"required"`
	Version uint  `json:"version" binding:"required"`
	Enabled *bool `json:"enabled" binding:"required"`
}
type Review struct {
	ID     uint   `json:"id" binding:"required"`
	Status string `json:"status" binding:"required,oneof=approved rejected"`
}
