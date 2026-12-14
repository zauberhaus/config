package types

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

type FileType int

const (
	UnknownFileType FileType = iota
	JSON
	YAML
)

type Extension struct {
	Name     string
	FileType FileType
}

// Extensions are the file name extensions of the config file types, as Load
// accepts them by default.
var Extensions = []Extension{
	{Name: ".json", FileType: JSON},
	{Name: ".yaml", FileType: YAML},
	{Name: ".yml", FileType: YAML},
}

func GetFileType(path string, extensions ...Extension) (FileType, error) {
	if len(extensions) == 0 {
		extensions = Extensions
	}

	// check if file is accessible
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		ext := strings.ToLower(filepath.Ext(path))
		for _, v := range extensions {
			if ext == v.Name {
				return v.FileType, nil
			}
		}

		return UnknownFileType, nil
	} else if err != nil {
		return UnknownFileType, err // Handles non-existent files or permission errors
	}

	// check if is dir
	if info.IsDir() {
		return UnknownFileType, fmt.Errorf("%s is a directory, not a file", path)
	}

	// try to find file extension
	ext := strings.ToLower(filepath.Ext(path))
	for _, v := range extensions {
		if ext == v.Name {
			return v.FileType, nil
		}
	}

	// try to detect format
	data, err := os.ReadFile(path)
	if err != nil {
		return UnknownFileType, err
	}

	// only a mapping can be a config file or a storage: a scalar, such as
	// "host=somehost", is valid YAML but not a config
	var out any
	if err := yaml.Unmarshal(data, &out); err != nil {
		return UnknownFileType, nil
	}

	if _, ok := out.(map[string]any); !ok {
		return UnknownFileType, nil
	}

	if json.Valid(data) {
		return JSON, nil
	}

	return YAML, nil
}
