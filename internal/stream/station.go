package stream

// Station represents an internet radio station.
type Station struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Genre     string `json:"genre,omitempty"`
	Favorite  bool   `json:"favorite,omitempty"`
	UserAdded bool   `json:"user_added,omitempty"`
}

// DefaultStations returns the curated initial list of radio stations
// with expired JWT tokens removed.
func DefaultStations() []Station {
	return []Station{
		{Name: "Hits Now", URL: "https://18863.live.streamtheworld.com/977_HITS_SC", Genre: "Top 40 / Pop"},
		{Name: "100 Hitz", URL: "https://pureplay.cdnstream1.com/6027_128.mp3", Genre: "Hits"},
		{Name: "Top 2000s", URL: "https://2000.streeemer.com/listen/2000s/radio.mp3", Genre: "2000s"},
		{Name: "Virgin Radio", URL: "https://stream.zeno.fm/agtp9c146qzuv", Genre: "Pop / Rock"},
		{Name: "Fox FM", URL: "https://cp11.serverse.com/proxy/foxfm/stream/;stream.mp3", Genre: "Hits"},
		{Name: "Heart 80s", URL: "https://media-ice.musicradio.com/Heart80sMP3", Genre: "80s"},
		{Name: "Chillout Radio", URL: "https://chillout.streeemer.com/listen/chillout/radio.mp3", Genre: "Chillout"},
		{Name: "Soft Rock Radio", URL: "https://gold.streamguys1.com/softrock.mp3", Genre: "Soft Rock"},
		{Name: "Hits of Bollywood", URL: "https://stream.zeno.fm/8ty8szwpwfeuv", Genre: "Bollywood"},
		{Name: "Radio Baingan", URL: "https://stream.zeno.fm/eyxg23ky4x8uv", Genre: "Hindi / Indie"},
		{Name: "Hindi Retro", URL: "https://stream.zeno.fm/v2zfmxef798uv", Genre: "Bollywood Retro"},
		{Name: "Bollywood Hits", URL: "https://stream.zeno.fm/rqqps6cbe3quv", Genre: "Bollywood"},
		{Name: "Radio City", URL: "https://stream.zeno.fm/pxc55r5uyc9uv", Genre: "Hindi / Pop"},
	}
}
