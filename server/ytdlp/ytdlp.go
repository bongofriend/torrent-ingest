package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/bongofriend/torrent-ingest/config"
	"github.com/bongofriend/torrent-ingest/models"
	"github.com/bongofriend/torrent-ingest/utils"
	"github.com/lrstanley/go-ytdlp"
)

var (
	ErrNotEnqueued error = errors.New("could not enqueue download")
)

const (
	maxParallelDownloadLimit int           = 5
	maxDownloadEnqueTimeout  time.Duration = 3 * time.Second
)

type AddDownloadRequest struct {
	Url      string
	UrlType  models.YoutubeUrlType
	Category models.MediaCategory
}

type YtdlpDownloadService interface {
	QueueDownload(ctx context.Context, request AddDownloadRequest) error
}

type YtdlpService interface {
	YtdlpDownloadService
	Start(ctx context.Context)
}

type ytdlpCommandFunc func() *ytdlp.Command

type ytdlpService struct {
	jobChan       chan AddDownloadRequest
	ytdlpCommands map[models.MediaCategory]ytdlpCommandFunc
	pathConfig    config.PathConfig
}

func configureForMusic() *ytdlp.Command {
	return ytdlp.New().
		PrintJSON().
		ExtractAudio().
		AudioFormat("aac").
		NoKeepVideo().
		NoOverwrites().
		EmbedThumbnail().
		EmbedMetadata().
		Continue().
		ExtractorArgs("youtube:player_client=android")

}

func configureForVideo() *ytdlp.Command {
	return ytdlp.New().
		PrintJSON().
		Format("mp4").
		NoOverwrites().
		Continue().
		EmbedChapters().
		EmbedMetadata().
		EmbedThumbnail().
		ExtractorArgs("youtube:player_client=android")
}

func NewYtlDlpService(pathConfig config.PathConfig) YtdlpService {
	return ytdlpService{
		pathConfig: pathConfig,
		jobChan:    make(chan AddDownloadRequest, maxParallelDownloadLimit),
		ytdlpCommands: map[models.MediaCategory]ytdlpCommandFunc{
			models.Music:  configureForMusic,
			models.Series: configureForVideo,
		},
	}
}

// QueueDownload implements YtdlpyService.
func (y ytdlpService) QueueDownload(ctx context.Context, request AddDownloadRequest) error {
	// Create a context that cancels itself after some time
	ctxWithTimeout, cancel := context.WithTimeout(ctx, maxDownloadEnqueTimeout)
	defer cancel()
	select {
	case <-ctxWithTimeout.Done():
		return ErrNotEnqueued
	case y.jobChan <- request:
		return nil
	}
}

// Start implements YtdlpService.
func (y ytdlpService) Start(ctx context.Context) {
	defer func() {
		close(y.jobChan)
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case job, ok := <-y.jobChan:
			if !ok {
				return
			}
			if err := y.handleDownload(ctx, job); err != nil {
				log.Println(err)
				continue
			}
		}
	}
}

func (y ytdlpService) handleDownload(ctx context.Context, job AddDownloadRequest) error {
	log.Printf("Downloading Youtube URL %s as %s for media category %s", job.Url, job.UrlType, job.Category)
	workingDir, err := os.MkdirTemp("", "ytldlp*")
	if err != nil {
		return err
	}
	defer func() {
		os.RemoveAll(workingDir)
	}()
	commandFunc, ok := y.ytdlpCommands[job.Category]
	if !ok {
		return fmt.Errorf("media catefory %s not supported by ytdlp", job.Category)
	}
	ytdlpCmd := commandFunc().
		Paths(workingDir)
	if job.UrlType != models.Playlist {
		ytdlpCmd = ytdlpCmd.NoPlaylist()
	}
	_, err = ytdlpCmd.Run(ctx, job.Url)
	if err != nil {
		return err
	}
	if err := utils.CopyRecursive(y.pathConfig, job.Category, workingDir); err != nil {
		return err
	}
	log.Printf("Finished downloading Youtube URL %s as %s for media category %s", job.Url, job.UrlType, job.Category)
	return nil
}
