package utils

import (
	"errors"
	"fmt"
	"io"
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

func CopyRecursive(pathConfig config.PathConfig, category models.MediaCategory, sourceBasePath string) error {
	return CopyRecursiveWithFileMode(pathConfig, category, sourceBasePath, 0666)
}

func CopyRecursiveWithFileMode(pathConfig config.PathConfig, category models.MediaCategory, sourceBasePath string, mode os.FileMode) error {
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
		return ErrUnknownCategoryType{category: category}
	}
	if len(dest) == 0 {
		return ErrNoCategoryPathDefined{category: category}
	}
	_, err := os.Stat(dest)
	if err != nil && errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(dest, mode); err != nil {
			return err
		}
	}
	return copyRecursiveHelper(sourceBasePath, dest, mode)
}

func copyRecursiveHelper(sourcePath, destinationPath string, mode os.FileMode) error {
	sourceFileStat, err := os.Stat(sourcePath)
	if err != nil {
		return err
	}
	if sourceFileStat.Mode().IsRegular() {
		_, err := os.Stat(destinationPath)
		if err == nil {
			return nil
		}
		destinationFile, err := os.Create(destinationPath)
		if err != nil {
			return err
		}
		defer destinationFile.Close()
		sourceFile, err := os.Open(sourcePath)
		if err != nil {
			return err
		}
		defer sourceFile.Close()
		if _, err := io.Copy(destinationFile, sourceFile); err != nil {
			return err
		}
		return nil
	}
	dirEntries, err := os.ReadDir(sourcePath)
	if err != nil {
		return err
	}
	for _, e := range dirEntries {
		destinationDirPath := filepath.Join(destinationPath, filepath.Base(e.Name()))
		if e.Type().IsDir() {
			_, err := os.Stat(destinationDirPath)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					if err := os.MkdirAll(destinationDirPath, mode); err != nil {
						return err
					}
				} else {
					return err
				}

			}

		}
		if err := copyRecursiveHelper(filepath.Join(sourcePath, e.Name()), destinationDirPath, mode); err != nil {
			return err
		}
	}
	return nil
}
