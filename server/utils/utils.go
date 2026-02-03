package utils

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/bongofriend/torrent-ingest/config"
	"github.com/bongofriend/torrent-ingest/models"
)

type ErrUnknownCategoryType struct {
	category models.MediaCategory
}

func (e ErrUnknownCategoryType) Error() string {
	return fmt.Sprintf("Unknown media category %s", e.category)
}

type ErrNoCategoryPathDefined struct {
	category models.MediaCategory
}

func (e ErrNoCategoryPathDefined) Error() string {
	return fmt.Sprintf("No destination configured for category %s. Skipping", e.category)
}

func GetDestinationPath(pathConfig config.PathConfig, category models.MediaCategory) (string, error) {
	var dest string
	switch category {
	case models.Audiobook:
		dest = pathConfig.Destinations.Audiobooks
	case models.Anime:
		dest = pathConfig.Destinations.Anime
	case models.Series:
		dest = pathConfig.Destinations.Series
	case models.Movies:
		dest = pathConfig.Destinations.Movie
	case models.Music:
		dest = pathConfig.Destinations.Music
	default:
		return "", ErrUnknownCategoryType{category: category}
	}
	if len(dest) == 0 {
		return "", ErrNoCategoryPathDefined{category: category}
	}
	return dest, nil
}

func CopyFile(srcFilePath, destFilePath string, mode fs.FileMode) error {
	destBasePath := filepath.Base(destFilePath)
	_, err := os.Stat(destBasePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.MkdirAll(destBasePath, mode); err != nil {
				return err
			}
		} else {
			return err
		}
	}
	destStat, err := os.Stat(destFilePath)
	if err == nil {
		if destStat.IsDir() {
			if err = os.RemoveAll(destFilePath); err != nil {
				return err
			}
		} else {
			if err := os.Remove(destFilePath); err != nil {
				return err
			}
		}
	}
	srcFile, err := os.Open(srcFilePath)
	if err != nil {
		return err
	}
	defer srcFile.Close()
	destFile, err := os.Create(destFilePath)
	if err != nil {
		return err
	}
	defer destFile.Close()
	if _, err := io.Copy(destFile, srcFile); err != nil {
		return err
	}
	return nil
}

func CopyDirectory(srcPath, destPath string) error {
	srcStat, err := os.Stat(srcPath)
	if err != nil {
		return err
	}
	if !srcStat.IsDir() {
		return fmt.Errorf("not a directory: %s", srcPath)
	}
	return os.CopyFS(destPath, os.DirFS(srcPath))
}
