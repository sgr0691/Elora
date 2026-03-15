package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type FileSystem interface {
	TrackOperation(ctx context.Context, path string, op string) error
	RecordCreate(ctx context.Context, path string, content []byte) error
	RecordModify(ctx context.Context, path string, content []byte) error
	RecordDelete(ctx context.Context, path string) error
	RecordRename(ctx context.Context, oldPath string, newPath string) error
	GetDiffs() []FileDiff
	Clear() error
}

type OverlayFS struct {
	mu          sync.RWMutex
	diffs       []FileDiff
	baseDir     string
	overlayDir  string
	whiteoutDir string
}

func NewOverlayFS(baseDir string) (FileSystem, error) {
	overlayDir := filepath.Join(baseDir, "overlay")
	whiteoutDir := filepath.Join(overlayDir, "whiteouts")

	if err := os.MkdirAll(whiteoutDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create overlay directories: %w", err)
	}

	return &OverlayFS{
		diffs:       []FileDiff{},
		baseDir:     baseDir,
		overlayDir:  overlayDir,
		whiteoutDir: whiteoutDir,
	}, nil
}

func (o *OverlayFS) TrackOperation(ctx context.Context, path string, op string) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	diff := FileDiff{
		Path:      path,
		Operation: op,
	}

	o.diffs = append(o.diffs, diff)
	return nil
}

func (o *OverlayFS) RecordCreate(ctx context.Context, path string, content []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	hash := hashContent(content)

	diff := FileDiff{
		Path:        path,
		Operation:   "CREATE",
		ContentHash: hash,
	}

	o.diffs = append(o.diffs, diff)

	if err := o.createWhiteout(path); err != nil {
		return fmt.Errorf("failed to create whiteout for %s: %w", path, err)
	}

	return nil
}

func (o *OverlayFS) RecordModify(ctx context.Context, path string, content []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	hash := hashContent(content)

	diff := FileDiff{
		Path:        path,
		Operation:   "MODIFY",
		ContentHash: hash,
	}

	o.diffs = append(o.diffs, diff)

	return nil
}

func (o *OverlayFS) RecordDelete(ctx context.Context, path string) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	diff := FileDiff{
		Path:      path,
		Operation: "DELETE",
	}

	o.diffs = append(o.diffs, diff)

	if err := o.createWhiteout(path); err != nil {
		return fmt.Errorf("failed to create whiteout for %s: %w", path, err)
	}

	return nil
}

func (o *OverlayFS) RecordRename(ctx context.Context, oldPath string, newPath string) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	diff := FileDiff{
		Path:      newPath,
		Operation: "RENAME",
		OldPath:   oldPath,
	}

	o.diffs = append(o.diffs, diff)

	return nil
}

func (o *OverlayFS) GetDiffs() []FileDiff {
	o.mu.RLock()
	defer o.mu.RUnlock()

	result := make([]FileDiff, len(o.diffs))
	copy(result, o.diffs)

	return result
}

func (o *OverlayFS) Clear() error {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.diffs = []FileDiff{}

	if err := os.RemoveAll(o.overlayDir); err != nil {
		return fmt.Errorf("failed to clear overlay: %w", err)
	}

	if err := os.MkdirAll(o.whiteoutDir, 0755); err != nil {
		return fmt.Errorf("failed to recreate whiteout dir: %w", err)
	}

	return nil
}

func (o *OverlayFS) createWhiteout(path string) error {
	relPath, err := filepath.Rel(o.baseDir, path)
	if err != nil {
		return err
	}

	whiteoutPath := filepath.Join(o.whiteoutDir, relPath+".wh")

	if err := os.MkdirAll(filepath.Dir(whiteoutPath), 0755); err != nil {
		return err
	}

	_, err = os.Create(whiteoutPath)
	return err
}

func hashContent(content []byte) string {
	hash := sha256.Sum256(content)
	return hex.EncodeToString(hash[:])
}

type InMemoryFS struct {
	mu    sync.RWMutex
	diffs []FileDiff
}

func NewInMemoryFS() FileSystem {
	return &InMemoryFS{
		diffs: []FileDiff{},
	}
}

func (fs *InMemoryFS) TrackOperation(ctx context.Context, path string, op string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	fs.diffs = append(fs.diffs, FileDiff{
		Path:      path,
		Operation: op,
	})

	return nil
}

func (fs *InMemoryFS) RecordCreate(ctx context.Context, path string, content []byte) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	fs.diffs = append(fs.diffs, FileDiff{
		Path:        path,
		Operation:   "CREATE",
		ContentHash: hashContent(content),
	})

	return nil
}

func (fs *InMemoryFS) RecordModify(ctx context.Context, path string, content []byte) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	fs.diffs = append(fs.diffs, FileDiff{
		Path:        path,
		Operation:   "MODIFY",
		ContentHash: hashContent(content),
	})

	return nil
}

func (fs *InMemoryFS) RecordDelete(ctx context.Context, path string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	fs.diffs = append(fs.diffs, FileDiff{
		Path:      path,
		Operation: "DELETE",
	})

	return nil
}

func (fs *InMemoryFS) RecordRename(ctx context.Context, oldPath string, newPath string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	fs.diffs = append(fs.diffs, FileDiff{
		Path:      newPath,
		Operation: "RENAME",
		OldPath:   oldPath,
	})

	return nil
}

func (fs *InMemoryFS) GetDiffs() []FileDiff {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	result := make([]FileDiff, len(fs.diffs))
	copy(result, fs.diffs)

	return result
}

func (fs *InMemoryFS) Clear() error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	fs.diffs = []FileDiff{}
	return nil
}

type FileOp struct {
	Path      string
	Operation string
	Mode      string
	Size      int64
	Timestamp time.Time
}

func CaptureFileOp(path string, op string) FileOp {
	return FileOp{
		Path:      path,
		Operation: op,
		Timestamp: time.Now(),
	}
}
