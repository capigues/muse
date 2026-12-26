package streamcount

type TrackStats struct {
	TrackID   string `json:"track_id"`
	Title     string `json:"title"`
	Streams   int64  `json:"streams"`
	Downloads int64  `json:"downloads"`
	Likes     int64  `json:"likes"`
}

type MixtapeAnalytics struct {
	MixtapeID      string       `json:"mixtape_id"`
	ModelID        string       `json:"model_id"`
	WindowDays     int          `json:"window_days"`
	TotalStreams   int64        `json:"total_streams"`
	TotalDownloads int64        `json:"total_downloads"`
	TotalLikes     int64        `json:"total_likes"`
	Tracks         []TrackStats `json:"tracks"`
}
