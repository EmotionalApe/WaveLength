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
		// Hindi / Bollywood
		{Name: "Radio Mirchi", URL: "https://eu8.fastcast4u.com/proxy/clyedupq?mp=%2F1", Genre: "Hindi / Bollywood"},
		{Name: "Hits of Bollywood", URL: "https://stream.zeno.fm/8ty8szwpwfeuv", Genre: "Bollywood"},
		{Name: "Bollywood Hits", URL: "https://stream.zeno.fm/rqqps6cbe3quv", Genre: "Bollywood"},
		{Name: "Bolly Bop Hindi FM", URL: "https://s3.radio.co/s2f19d44d0/listen", Genre: "Hindi / Bollywood"},
		{Name: "Hindi Retro", URL: "https://stream.zeno.fm/v2zfmxef798uv", Genre: "Bollywood Retro"},

		// English Hits & Pop
		{Name: "Hits Now", URL: "https://18863.live.streamtheworld.com/977_HITS_SC", Genre: "English / Top 40"},
		{Name: "100 Hitz", URL: "https://pureplay.cdnstream1.com/6027_128.mp3", Genre: "English / Hits"},
		{Name: "SUN FM", URL: "https://radio.lotustechnologieslk.net:2020/stream/sunfmgarden", Genre: "English / Pop"},
		{Name: "EFM", URL: "https://a3.asurahosting.com/listen/efm/radio.mp3", Genre: "English / Pop"},
		{Name: "Virgin Radio", URL: "https://stream.zeno.fm/agtp9c146qzuv", Genre: "English / Pop & Rock"},
		{Name: "Fox FM", URL: "https://cp11.serverse.com/proxy/foxfm/stream/;stream.mp3", Genre: "English / Hits"},

		// Decades, Chill & Dance
		{Name: "Top 2000s", URL: "https://2000.streeemer.com/listen/2000s/radio.mp3", Genre: "English / 2000s"},
		{Name: "Heart 80s", URL: "https://media-ice.musicradio.com/Heart80sMP3", Genre: "English / 80s"},
		{Name: "Soft Rock Radio", URL: "https://gold.streamguys1.com/softrock.mp3", Genre: "English / Soft Rock"},
		{Name: "Chillout Radio", URL: "https://chillout.streeemer.com/listen/chillout/radio.mp3", Genre: "Chillout"},
		{Name: "Dance FM", URL: "https://streams.dancefm.net/mp3", Genre: "Dance"},

		// News & Talk
		{Name: "BBC World Service", URL: "https://stream.live.vc.bbcmedia.co.uk/bbc_world_service", Genre: "English / News"},
	}
}
