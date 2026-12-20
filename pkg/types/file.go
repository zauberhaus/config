// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package types

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

type FileType int

// maxDetectSize is the size up to which GetFileType reads a file to detect
// its type.
const maxDetectSize = 1 << 20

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
	data, err := readFile(path, info)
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

// readFile reads the file at path, which info describes, to detect its type:
// at most maxDetectSize bytes, and only if it's still the file of info.
func readFile(path string, info os.FileInfo) ([]byte, error) {
	// opening e.g. a FIFO would block, reading a device might not end
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}

	f, err := os.Open(path) // #nosec G304 -- the caller gives the config file, it's only read to detect its type
	if err != nil {
		return nil, err
	}

	defer func() { _ = f.Close() }()

	// the file may have been replaced since the check
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}

	if !os.SameFile(info, fi) {
		return nil, fmt.Errorf("%s changed while opening it", path)
	}

	data, err := io.ReadAll(io.LimitReader(f, maxDetectSize+1))
	if err != nil {
		return nil, err
	}

	if len(data) > maxDetectSize {
		return nil, fmt.Errorf("%s is too large to detect its type (more than %d bytes)", path, maxDetectSize)
	}

	return data, nil
}
