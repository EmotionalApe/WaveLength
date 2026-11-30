package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gopxl/beep"
	"github.com/gopxl/beep/mp3"
	"github.com/gopxl/beep/speaker"
)

const speakerSampleRate = beep.SampleRate(44100)

type Station struct {
	Name string
	URL  string
}

var stations = []Station{
	{Name: "Hits Now ", URL: "https://18863.live.streamtheworld.com/977_HITS_SC"},
	{Name: "100 Hitz", URL: "https://pureplay.cdnstream1.com/6027_128.mp3"},
	{Name: "Top 2000s", URL: "https://2000.streeemer.com/listen/2000s/radio.mp3"},
	{Name: "Virgin Radio", URL: "https://stream-155.zeno.fm/agtp9c146qzuv?zs=lxaXquchRCqswfTwdCqLbg"},
	{Name: "Fox FM ", URL: "https://cp11.serverse.com/proxy/foxfm/stream/;stream.mp3"},
	// {Name: "Radio City Metal ", URL: "https://stream-144.zeno.fm/apxnpe2zrf9uv?zs=PDAh_CNpQfCnQqGvtGMZEw"},
	{Name: "Heart 80s", URL: "https://media-ice.musicradio.com/Heart80sMP3"},
	{Name: "Chillout Radio", URL: "https://chillout.streeemer.com/listen/chillout/radio.mp3"},
	{Name: "Soft Rock Radio", URL: "https://gold.streamguys1.com/softrock.mp3"},
	{Name: "Hits of Bollywood", URL: "https://stream-176.zeno.fm/8ty8szwpwfeuv?zt=eyJhbGciOiJIUzI1NiJ9.eyJzdHJlYW0iOiI4dHk4c3p3cHdmZXV2IiwiaG9zdCI6InN0cmVhbS0xNzYuemVuby5mbSIsInJ0dGwiOjUsImp0aSI6Ik1ncDNmSGFUUlZxclVNWmFXWldjUmciLCJpYXQiOjE3Mjk1MDk1OTMsImV4cCI6MTcyOTUwOTY1M30.Eg-lakl2Y-DIPKo0fskuXQnvHnys5vHl_JsBPFNDHKs"},
	{Name: "Radio Baingan", URL: "https://stream-144.zeno.fm/eyxg23ky4x8uv?zt=eyJhbGciOiJIUzI1NiJ9.eyJzdHJlYW0iOiJleXhnMjNreTR4OHV2IiwiaG9zdCI6InN0cmVhbS0xNDQuemVuby5mbSIsInJ0dGwiOjUsImp0aSI6IjllSkxnaUg4U3hlZG9JcDBaY3kyNnciLCJpYXQiOjE3Mjk1MDk0MjEsImV4cCI6MTcyOTUwOTQ4MX0.YTdLdecrSkmHiDHWpbuVDsq2D16R3QrYlDLu7ZpaLhw"},
	// {Name: "Mirchi Top20", URL: "https://drive.uber.radio/uber/bollywoodnow/icecast.audio"},
	{Name: "Hindi Retro", URL: "https://stream-172.zeno.fm/v2zfmxef798uv?zt=eyJhbGciOiJIUzI1NiJ9.eyJzdHJlYW0iOiJ2MnpmbXhlZjc5OHV2IiwiaG9zdCI6InN0cmVhbS0xNzIuemVuby5mbSIsInJ0dGwiOjUsImp0aSI6ImRKUG1HTmE1UzJPeWhQTmhiV0pubmciLCJpYXQiOjE3Mjk1MDM3NzcsImV4cCI6MTcyOTUwMzgzN30.RKP2m4Bs7yD-aKOIKi1qfanJMGqlS078PG4nLLiBy5c"},
	// {Name: "Mirchi Love", URL: "https://stream-142.zeno.fm/pxc55r5uyc9uv?zs=ZHx1l_tVQRKBuRaR5Tmmiw"},
	{Name: "Non Stop Hindi", URL: "https://www.liveradio.es/http://198.178.123.14:8216/stream"},
	{Name: "Bollywood Hits ", URL: "https://stream-142.zeno.fm/rqqps6cbe3quv?zs=qV1P76HuQwCcMNbro4nllQ&rj-ttl=5&rj-tok=AAABccQyYG8AGJ3KW_903"},
	// {Name: "Big FM ", URL: "https://funasia.streamguys1.com/bigdallas"},
	{Name: "Radio City ", URL: "https://stream-142.zeno.fm/pxc55r5uyc9uv?zs=ZHx1l_tVQRKBuRaR5Tmmiw"},
}

// Goroutine function for playing the radio stream
func playStation(ctx context.Context, station Station, done chan<- struct{}) {
	defer close(done)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, station.URL, nil)
	if err != nil {
		fmt.Printf("Failed to create request for %s: %v\n", station.Name, err)
		return
	}

	// Fetch the stream from the station
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			fmt.Printf("Failed to connect to %s: %v\n", station.Name, err)
		}
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		fmt.Printf("Station %s returned HTTP %s\n", station.Name, resp.Status)
		return
	}

	// Decode the MP3 stream
	streamer, format, err := mp3.Decode(resp.Body)
	if err != nil {
		if ctx.Err() == nil {
			fmt.Printf("Failed to decode %s stream: %v\n", station.Name, err)
		}
		return
	}
	defer streamer.Close()

	var stream beep.Streamer = streamer
	if format.SampleRate != speakerSampleRate {
		stream = beep.Resample(4, format.SampleRate, speakerSampleRate, streamer)
	}

	// Inform user that the station is playing
	fmt.Printf("\nPlaying %s... (type 'stop' to go back to menu)\n", station.Name)

	// Buffered channel so the callback never blocks speaker's internal mutex
	donePlaying := make(chan struct{}, 1)

	// Play the stream in the background and handle the callback
	speaker.Play(beep.Seq(stream, beep.Callback(func() {
		select {
		case donePlaying <- struct{}{}:
		default:
		}
	})))

	// Keep checking for stop signal or stream ending
	select {
	case <-ctx.Done():
		fmt.Println("Stopping current station...")
		speaker.Clear()
	case <-donePlaying:
		if ctx.Err() == nil {
			fmt.Println("Stream finished.")
		}
	}
}

func showMainMenu() {
	fmt.Println("Welcome to Online Radio Player ♪♫ ")

	// Display available stations
	for i, station := range stations {
		fmt.Printf("%d. %s\n", i+1, station.Name)
	}
}

func main() {
	// Initialize the speaker once for the lifetime of the process
	if err := speaker.Init(speakerSampleRate, speakerSampleRate.N(time.Second/10)); err != nil {
		log.Fatalf("Failed to initialize speaker: %v", err)
	}

	var cancel context.CancelFunc
	var playDone chan struct{}

	stopCurrent := func() {
		if cancel != nil {
			cancel()
			<-playDone
			cancel = nil
			playDone = nil
		}
	}

	// Buffered reader for user input
	reader := bufio.NewReader(os.Stdin)

	for {
		if playDone == nil {
			// Display main menu
			showMainMenu()

			// User input to select a station
			fmt.Print("Enter Station Number (or 0 to quit): ")
			input, _ := reader.ReadString('\n')
			input = strings.TrimSpace(input)

			// Handle quitting
			if input == "0" {
				fmt.Println("Exiting radio player!")
				break
			}

			// Parse station number
			var stationNumber int
			fmt.Sscanf(input, "%d", &stationNumber)
			if stationNumber < 1 || stationNumber > len(stations) {
				fmt.Println("Invalid station number.")
				continue
			}

			// Select the station based on user input
			selectedStation := stations[stationNumber-1]

			var ctx context.Context
			ctx, cancel = context.WithCancel(context.Background())
			playDone = make(chan struct{})

			// Start playing the selected station in a goroutine
			go playStation(ctx, selectedStation, playDone)
		}

		// Wait for user command while playing
		fmt.Print("Enter 'stop' to go back to menu (or 0 to quit): ")
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)

		switch strings.ToLower(input) {
		case "stop":
			stopCurrent()
		case "0":
			stopCurrent()
			fmt.Println("Exiting radio player!")
			return
		}
	}
}
