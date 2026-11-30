package stream

// Station represents an internet radio station.
type Station struct {
	Name  string
	URL   string
	Genre string
}

// DefaultStations returns the curated initial list of radio stations.
func DefaultStations() []Station {
	return []Station{
		{Name: "Hits Now", URL: "https://18863.live.streamtheworld.com/977_HITS_SC", Genre: "Top 40 / Pop"},
		{Name: "100 Hitz", URL: "https://pureplay.cdnstream1.com/6027_128.mp3", Genre: "Hits"},
		{Name: "Top 2000s", URL: "https://2000.streeemer.com/listen/2000s/radio.mp3", Genre: "2000s"},
		{Name: "Virgin Radio", URL: "https://stream-155.zeno.fm/agtp9c146qzuv?zs=lxaXquchRCqswfTwdCqLbg", Genre: "Pop / Rock"},
		{Name: "Fox FM", URL: "https://cp11.serverse.com/proxy/foxfm/stream/;stream.mp3", Genre: "Hits"},
		{Name: "Heart 80s", URL: "https://media-ice.musicradio.com/Heart80sMP3", Genre: "80s"},
		{Name: "Chillout Radio", URL: "https://chillout.streeemer.com/listen/chillout/radio.mp3", Genre: "Chillout"},
		{Name: "Soft Rock Radio", URL: "https://gold.streamguys1.com/softrock.mp3", Genre: "Soft Rock"},
		{Name: "Hits of Bollywood", URL: "https://stream-176.zeno.fm/8ty8szwpwfeuv?zt=eyJhbGciOiJIUzI1NiJ9.eyJzdHJlYW0iOiI4dHk4c3p3cHdmZXV2IiwiaG9zdCI6InN0cmVhbS0xNzYuemVuby5mbSIsInJ0dGwiOjUsImp0aSI6Ik1ncDNmSGFUUlZxclVNWmFXWldjUmciLCJpYXQiOjE3Mjk1MDk1OTMsImV4cCI6MTcyOTUwOTY1M30.Eg-lakl2Y-DIPKo0fskuXQnvHnys5vHl_JsBPFNDHKs", Genre: "Bollywood"},
		{Name: "Radio Baingan", URL: "https://stream-144.zeno.fm/eyxg23ky4x8uv?zt=eyJhbGciOiJIUzI1NiJ9.eyJzdHJlYW0iOiJleXhnMjNreTR4OHV2IiwiaG9zdCI6InN0cmVhbS0xNDQuemVuby5mbSIsInJ0dGwiOjUsImp0aSI6IjllSkxnaUg4U3hlZG9JcDBaY3kyNnciLCJpYXQiOjE3Mjk1MDk0MjEsImV4cCI6MTcyOTUwOTQ4MX0.YTdLdecrSkmHiDHWpbuVDsq2D16R3QrYlDLu7ZpaLhw", Genre: "Hindi / Indie"},
		{Name: "Hindi Retro", URL: "https://stream-172.zeno.fm/v2zfmxef798uv?zt=eyJhbGciOiJIUzI1NiJ9.eyJzdHJlYW0iOiJ2MnpmbXhlZjc5OHV2IiwiaG9zdCI6InN0cmVhbS0xNzIuemVuby5mbSIsInJ0dGwiOjUsImp0aSI6ImRKUG1HTmE1UzJPeWhQTmhiV0pubmciLCJpYXQiOjE3Mjk1MDM3NzcsImV4cCI6MTcyOTUwMzgzN30.RKP2m4Bs7yD-aKOIKi1qfanJMGqlS078PG4nLLiBy5c", Genre: "Bollywood Retro"},
		{Name: "Non Stop Hindi", URL: "https://www.liveradio.es/http://198.178.123.14:8216/stream", Genre: "Hindi"},
		{Name: "Bollywood Hits", URL: "https://stream-142.zeno.fm/rqqps6cbe3quv?zs=qV1P76HuQwCcMNbro4nllQ&rj-ttl=5&rj-tok=AAABccQyYG8AGJ3KW_903", Genre: "Bollywood"},
		{Name: "Radio City", URL: "https://stream-142.zeno.fm/pxc55r5uyc9uv?zs=ZHx1l_tVQRKBuRaR5Tmmiw", Genre: "Hindi / Pop"},
	}
}
