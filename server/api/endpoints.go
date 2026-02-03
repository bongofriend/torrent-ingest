package api

import (
	"encoding/json"
	"io"
	"log"
	"net/http"

	"github.com/bongofriend/torrent-ingest/models"
	"github.com/bongofriend/torrent-ingest/torrent"
	"github.com/bongofriend/torrent-ingest/ytdlp"
	validation "github.com/go-ozzo/ozzo-validation"
)

const (
	uploadMaxFileSize       int64  = 1 * 1024 * 1024 //1 MB file limit
	fileUploadFormName      string = "torrent"
	mediaCategoryQueryParam string = "category"
)

type magnetLinkRequestBody struct {
	Category   models.MediaCategory `json:"category"`
	MagnetLink string               `json:"magnetLink"`
}

func (m magnetLinkRequestBody) Validate() error {
	return validation.ValidateStruct(&m,
		validation.Field(&m.Category),
		validation.Field(&m.MagnetLink, validation.Required),
	)
}

type torrentFileRequestBody struct {
	Category           models.MediaCategory
	TorrentFileContent []byte
}

func (t torrentFileRequestBody) Validate() error {
	return validation.ValidateStruct(&t,
		validation.Field(&t.Category),
		validation.Field(&t.TorrentFileContent, validation.NilOrNotEmpty),
	)
}

type ytdlpDownlinkRequest struct {
	Category       models.MediaCategory  `json:"category"`
	YoutubeUrlType models.YoutubeUrlType `json:"urlType"`
	YoutubeUrl     string                `json:"url"`
}

func (y ytdlpDownlinkRequest) Validate() error {
	return validation.ValidateStruct(&y,
		validation.Field(&y.Category),
		validation.Field(&y.YoutubeUrlType),
		validation.Field(&y.YoutubeUrl, validation.Required),
	)
}

func registerEndpoints(mux *http.ServeMux, transmissionClient torrent.TransmissionClient, ytdlpDownloadService ytdlp.YtdlpDownloadService) {
	mux.HandleFunc("POST /torrent/magnetlink", handleMagnetLink(transmissionClient))
	mux.HandleFunc("POST /torrent/file", handleTorrentFile(transmissionClient))
	mux.HandleFunc("POST /youtube/download", handleYoutubeDownload(ytdlpDownloadService))
	mux.HandleFunc("GET /health", handleHealth)
}

func handleMagnetLink(transmissionClient torrent.TransmissionClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var requestBody magnetLinkRequestBody
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			log.Println(err)
			internalServerError(w)
			return
		}
		if err := requestBody.Validate(); err != nil {
			log.Println(err)
			badRequest(w)
			return
		}

		if _, err := transmissionClient.AddMagnetLink(r.Context(), torrent.AddMagnetLinkRequest{
			Category:   requestBody.Category,
			MagnetLink: requestBody.MagnetLink,
		}); err != nil {
			log.Println(err)
			internalServerError(w)
		}
	}
}

func handleTorrentFile(transmissionClient torrent.TransmissionClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		queryValue := r.URL.Query().Get(mediaCategoryQueryParam)
		if len(queryValue) == 0 {
			log.Print("No media category found in request")
			http.Error(w, badRequestMessage, http.StatusBadRequest)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, uploadMaxFileSize)
		file, _, err := r.FormFile(fileUploadFormName)
		if err != nil {
			log.Println(err)
			badRequest(w)
			return
		}

		content, err := io.ReadAll(file)
		if err != nil {
			log.Println(err)
			internalServerError(w)
			return
		}
		file.Close()

		request := torrentFileRequestBody{
			Category:           models.MediaCategory(queryValue),
			TorrentFileContent: content,
		}

		if err := request.Validate(); err != nil {
			log.Println(err)
			badRequest(w)
			return
		}

		if _, err := transmissionClient.AddTorrentFile(r.Context(), torrent.AddTorrentFileRequest{
			Category:           request.Category,
			TorrentFileContent: request.TorrentFileContent,
		}); err != nil {
			log.Println(err)
			internalServerError(w)
			return
		}
	}

}

func handleYoutubeDownload(ytdlpDownloadService ytdlp.YtdlpDownloadService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var requestBody ytdlpDownlinkRequest
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			log.Println(err)
			internalServerError(w)
			return
		}
		if err := requestBody.Validate(); err != nil {
			log.Println(err)
			badRequest(w)
			return
		}
		downloadRequest := ytdlp.AddDownloadRequest{
			Url:      requestBody.YoutubeUrl,
			UrlType:  requestBody.YoutubeUrlType,
			Category: requestBody.Category,
		}
		if err := ytdlpDownloadService.QueueDownload(r.Context(), downloadRequest); err != nil {
			log.Println(err)
			internalServerError(w)
			return
		}
	}
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
