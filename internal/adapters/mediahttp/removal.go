package mediahttp

import (
	"context"
	"errors"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"os"
	"path/filepath"
)

func (e *Executor) RemoveResult(ctx context.Context, result downloads.Result) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if result.Root == "" || !filepath.IsAbs(result.Root) || !filepath.IsLocal(result.RelativePath) || result.RelativePath == "." {
		return false, errors.New("保存文件路径无效")
	}
	root, err := os.OpenRoot(result.Root)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer root.Close()
	info, err := root.Lstat(result.RelativePath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("文件已被替换或不是普通文件")
	}
	if !e.Verify(ctx, result, false) {
		return false, errors.New("文件内容已变化，未删除")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err = root.Remove(result.RelativePath); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	// Only empty ancestor directories are removed; never the output root.
	for dir := filepath.Dir(result.RelativePath); dir != "."; dir = filepath.Dir(dir) {
		info, err := root.Lstat(dir)
		if err != nil || !info.IsDir() {
			break
		}
		if err = root.Remove(dir); err != nil {
			break
		}
	}
	return true, nil
}
