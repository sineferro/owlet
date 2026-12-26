// SPDX-License-Identifier: Apache-2.0

package mokka

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/sineferro/owlet/internal/state"
)

// Keep keeps Mokka's files in a directory in step with the state file, until ctx is done. After an error, the files are those of
// the last good state. It calls warn when a value of the state becomes unusable, and for the mistakes in the GPU file that the
// first state reveals. It calls ready once both files are written.
func Keep(ctx context.Context, file string, g *GPUs, dir string, warn func(string), ready func() error) error {
	// Check the directory now, because the first write may come much later.
	if _, err := os.ReadDir(dir); err != nil {
		return err
	}
	var warned map[string]string
	readyOnce := sync.OnceValue(ready)
	return state.Watch(ctx, file, func(m state.Machine) error {
		files, err := g.Files(m)
		if err != nil {
			return err
		}
		if warned == nil {
			for _, mistake := range files.Mistakes {
				warn(mistake)
			}
		}
		for _, key := range slices.Sorted(maps.Keys(files.Amiss)) {
			if _, was := warned[key]; !was {
				warn(key + " " + files.Amiss[key])
			}
		}
		warned = files.Amiss
		// Write this one first: a program that starts between the two then sees no GPUs, rather than GPUs at 0 degrees with all
		// links up.
		if err := writeChanged(filepath.Join(dir, "overrides.yaml"), files.Overrides); err != nil {
			return err
		}
		if err := writeChanged(filepath.Join(dir, "config.yaml"), files.Config); err != nil {
			return err
		}
		return readyOnce()
	})
}

func writeChanged(path string, data []byte) error {
	if has, err := os.ReadFile(path); err == nil && bytes.Equal(data, has) {
		return nil
	}
	return state.Replace(path, data)
}
