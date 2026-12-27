package server

import (
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/jaehnri/website-backend/internal/journal"
	"github.com/jaehnri/website-backend/internal/spotify"
)

type Server struct {
	httpAddress   string
	spotifyClient *spotify.SpotifyClient
	journal       *journal.Journal
}

func NewServer(httpAddress string) *Server {
	return &Server{
		httpAddress:   httpAddress,
		spotifyClient: spotify.NewSpotifyClient(),
		journal:       journal.NewJournal(),
	}
}

func (s *Server) startHTTPServer() {
	log.Println("starting HTTP server")

	http.HandleFunc("/now-playing", s.spotifyClient.HandleNowPlaying)
	http.HandleFunc("/search", s.spotifyClient.HandleSearch)
	http.HandleFunc("/queue", s.spotifyClient.HandleQueue)
	http.HandleFunc("POST /albums", s.spotifyClient.HandleAlbum)
	http.HandleFunc("/top-artists", s.spotifyClient.HandleTopArtists)

	http.HandleFunc("GET /journal", s.journal.HandleGetEntries)
	http.HandleFunc("GET /journal/login", s.journal.HandleGetLogin)
	http.HandleFunc("POST /journal/login", s.journal.HandlePostLogin)
	http.HandleFunc("PUT /journal/{id}", s.journal.OnlyMe(s.journal.HandlePutEntry))
	http.HandleFunc("DELETE /journal/{id}", s.journal.OnlyMe(s.journal.HandleDeleteEntry))
	http.HandleFunc("GET /journal/pictures/{name}", s.journal.HandleGetPicture)
	http.HandleFunc("POST /journal/pictures", s.journal.OnlyMe(s.journal.HandlePostPicture))
	http.HandleFunc("POST /journal/drawings", s.journal.HandlePostDrawing)
	http.HandleFunc("GET /journal/drawings", s.journal.OnlyMe(s.journal.HandleGetDrawings))
	http.HandleFunc("POST /journal/drawings/{id}/approve", s.journal.OnlyMe(s.journal.HandleApproveDrawing))
	http.HandleFunc("DELETE /journal/drawings/{id}", s.journal.OnlyMe(s.journal.HandleDeleteDrawing))
	http.HandleFunc("POST /journal/questions", s.journal.HandlePostQuestion)
	http.HandleFunc("GET /journal/questions", s.journal.OnlyMe(s.journal.HandleGetQuestions))
	http.HandleFunc("DELETE /journal/questions/{id}", s.journal.OnlyMe(s.journal.HandleDeleteQuestion))
	http.HandleFunc("OPTIONS /journal/", journal.HandlePreflight)

	log.Fatal(http.ListenAndServe(s.httpAddress, nil))
}

func (s *Server) Run() {
	go s.startHTTPServer()

	sigint := make(chan os.Signal, 1)
	// interrupt signal sent from terminal
	signal.Notify(sigint, os.Interrupt)
	// sigterm signal sent from kubernetes (if I ever deploy this on kubernetes lol)
	signal.Notify(sigint, syscall.SIGTERM)

	<-sigint
	log.Fatal("SIGINT received, shutting down server")
}
