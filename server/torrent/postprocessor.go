package torrent

import (
	"context"
	"log"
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
}

func NewFinishedTorrentProcessor(t TransmissionClient, d config.PathConfig) FinishedTorrentPostProcessor {
	return finishedTorrentPostProcessor{
		client:            t,
		pathConfig:        d,
		concurrentJobChan: make(chan any, concurrentJobLimit),
	}
}

func (f finishedTorrentPostProcessor) Start(ctx context.Context, interval time.Duration) {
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

func (f finishedTorrentPostProcessor) poll(ctx context.Context, interval time.Duration, finishedTorrentsChan chan<- AddedTorrent) {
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

func (f finishedTorrentPostProcessor) handleFinishedTorrent(ctx context.Context, finishedTorrents <-chan AddedTorrent) {
	for {
		select {
		case <-ctx.Done():
			log.Println("Processing of finished torrents stopped")
			return
		case t := <-finishedTorrents:
			f.concurrentJobChan <- struct{}{}
			go func() {
				defer func() {
					<-f.concurrentJobChan
				}()
				if err := f.client.RemoveTorrent(ctx, t); err != nil {
					log.Println(err)
					return
				}
				for _, fi := range t.FileNames {
					if err := utils.CopyRecursive(f.pathConfig, t.Category, fi); err != nil {
						log.Println(err)
						return
					}
				}
			}()
		}
	}
}
