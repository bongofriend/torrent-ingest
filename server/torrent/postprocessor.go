package torrent

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/bongofriend/torrent-ingest/config"
	"github.com/bongofriend/torrent-ingest/utils"
)

const (
	concurrentJobLimit uint8 = 3
)

type FinishedTorrentPostProcessor interface {
	Start(ctx context.Context, interval time.Duration)
}

type finishedTorrentPostProcessor struct {
	client            TransmissionClient
	pathConfig        config.PathConfig
	concurrentJobChan chan any
	wg                *sync.WaitGroup
}

func NewFinishedTorrentProcessor(t TransmissionClient, d config.PathConfig) FinishedTorrentPostProcessor {
	return &finishedTorrentPostProcessor{
		client:            t,
		pathConfig:        d,
		concurrentJobChan: make(chan any, concurrentJobLimit),
		wg:                &sync.WaitGroup{},
	}
}

func (f *finishedTorrentPostProcessor) Start(ctx context.Context, interval time.Duration) {
	wg := &sync.WaitGroup{}
	finishedTorrentChan := make(chan AddedTorrent, 3)

	wg.Add(1)
	go func() {
		defer wg.Done()
		f.poll(ctx, interval, finishedTorrentChan)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		f.handleFinishedTorrent(ctx, finishedTorrentChan)
	}()

	wg.Wait()
}

func (f *finishedTorrentPostProcessor) poll(ctx context.Context, interval time.Duration, finishedTorrentsChan chan<- AddedTorrent) {
	ticker := time.NewTicker(interval)
	for {
		select {
		case <-ctx.Done():
			log.Println("Polling for finished torrents stopped")
			return
		case <-ticker.C:
			torrents, err := f.client.GetAllFinishedTorrents(ctx)
			if err != nil {
				log.Println(err)
				continue
			}
			for _, to := range torrents {
				finishedTorrentsChan <- to
			}
		}
	}
}

func (f *finishedTorrentPostProcessor) handleFinishedTorrent(ctx context.Context, finishedTorrents <-chan AddedTorrent) {
	for {
		select {
		case <-ctx.Done():
			log.Println("Processing of finished torrents stopped")
			return
		case t := <-finishedTorrents:
			f.concurrentJobChan <- struct{}{}
			f.wg.Add(1)
			go func() {
				defer func() {
					<-f.concurrentJobChan
					f.wg.Done()
				}()
				if err := f.client.RemoveTorrent(ctx, t); err != nil {
					log.Println(err)
					return
				}
				destBaseDir, err := utils.GetDestinationPath(f.pathConfig, t.Category)
				if err != nil {
					log.Println(err)
					return
				}
				for _, fi := range t.FileNames {
					dest := filepath.Join(destBaseDir, fi)
					src := filepath.Join(f.pathConfig.DownloadBasePath, fi)
					if err := utils.CopyFile(src, dest, 0x666); err != nil {
						log.Println(err)
						return
					}
					if err := os.Remove(src); err != nil {
						log.Println(err)
						return
					}
				}
			}()
		}
	}
}
