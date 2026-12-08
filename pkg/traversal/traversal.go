package traversal

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"sync"
)

type Traverser interface {
	Traverse() error
}

type FileWalker struct {
	inputPath     string
	workerCount   int
	workers       []QueueProcessor
	workerFactory func(int) QueueProcessor
}

// Traverse processes the must-gather directory and returns the worker and
// traversal errors. It lets the caller decide how to report and handle the
// failure instead of terminating the process from this package.
func (w *FileWalker) Traverse() error {
	return w.TraverseFiltered(nil)
}

// TraverseFiltered skips excluded paths relative to the input root. An excluded
// directory is pruned before any of its children are visited.
func (w *FileWalker) TraverseFiltered(exclude func(string) bool) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	wg := sync.WaitGroup{}
	errorCh := make(chan error, w.workerCount)
	queue := make(chan workerInput, w.workerCount)
	w.workers = make([]QueueProcessor, w.workerCount)
	for i := 0; i < w.workerCount; i++ {
		w.workers[i] = w.workerFactory(i + 1)
		wg.Add(1)
		go func(i int, queue chan workerInput, errorCh chan error) {
			w.workers[i].ProcessQueue(queue, errorCh)
			wg.Done()
		}(i, queue, errorCh)
	}

	collectionDone := make(chan struct{})
	var workerErrors []error
	go func(errorCh <-chan error) {
		defer close(collectionDone)
		for err := range errorCh {
			workerErrors = append(workerErrors, err)
			cancel()
		}
	}(errorCh)

	walkErr := filepath.WalkDir(w.inputPath, func(path string, dirEntry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return fs.SkipAll
		default:
		}

		if dirEntry.IsDir() && exclude == nil {
			return nil
		}
		relPath, err := filepath.Rel(w.inputPath, path)
		if err != nil {
			return err
		}
		if exclude != nil && exclude(relPath) {
			if dirEntry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !dirEntry.IsDir() {
			queue <- workerInput(relPath)
		}

		return nil
	})

	close(queue)
	wg.Wait()

	// Once all workers have exited, close the error channel and wait for the
	// collector so a buffered worker error cannot be missed.
	close(errorCh)
	<-collectionDone

	return errors.Join(append(workerErrors, walkErr)...)
}

func NewParallelFileWalker(inputPath string, workerCount int, workerFactory func(id int) QueueProcessor) *FileWalker {
	return &FileWalker{
		inputPath:     inputPath,
		workerCount:   workerCount,
		workerFactory: workerFactory,
	}
}
