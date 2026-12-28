package agentchat

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/iotames/sitecreator/internal/agentchatstore"
)

const (
	maxSnapshotFileBytes  = 20 << 20
	maxSnapshotTotalBytes = 200 << 20
)

// snapshotRoots 是运行前后做文件清单的站点子树：模板、静态资源与运行时清单。
// content/ 与 dist/ 是 CMS 数据的导出产物，由数据库快照与渲染重建覆盖，不逐文件快照。
var snapshotRoots = []string{"templates", "static", "runtime-manifest.json"}

// backupExcludedPrefixes 是不做运行前内容备份的大体积镜像源文件目录；
// 若助手直接改动或删除其中文件，该次运行会被标记为不可回滚并说明原因。
var backupExcludedPrefixes = []string{"static/source/"}

type fileState struct {
	Size    int64
	ModTime int64
}

type manifest map[string]fileState

// takeManifest 记录站点受管文件的 (size, mtime) 指纹；不读取文件内容。
func takeManifest(siteDir string) (manifest, error) {
	if strings.TrimSpace(siteDir) == "" {
		return nil, errors.New("agentchat: 站点目录为空")
	}
	info, err := os.Stat(siteDir)
	if err != nil {
		return nil, fmt.Errorf("agentchat: 读取站点目录: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("agentchat: 站点路径不是目录: %s", siteDir)
	}
	out := make(manifest)
	for _, root := range snapshotRoots {
		rootPath := filepath.Join(siteDir, filepath.FromSlash(root))
		rootInfo, err := os.Stat(rootPath)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("agentchat: 读取 %s: %w", root, err)
		}
		if !rootInfo.IsDir() {
			rel, relErr := filepath.Rel(siteDir, rootPath)
			if relErr != nil {
				return nil, relErr
			}
			out[filepath.ToSlash(rel)] = fileState{Size: rootInfo.Size(), ModTime: rootInfo.ModTime().UnixNano()}
			continue
		}
		err = filepath.WalkDir(rootPath, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(siteDir, path)
			if err != nil {
				return err
			}
			out[filepath.ToSlash(rel)] = fileState{Size: info.Size(), ModTime: info.ModTime().UnixNano()}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("agentchat: 遍历 %s: %w", root, err)
		}
	}
	return out, nil
}

// diffManifests 计算两次清单之间的新增、修改与删除；排序保证结果稳定。
func diffManifests(before, after manifest) []agentchatstore.FileChange {
	changes := make([]agentchatstore.FileChange, 0)
	for path, next := range after {
		prev, ok := before[path]
		if !ok {
			changes = append(changes, agentchatstore.FileChange{Path: path, Action: "add", Size: next.Size})
			continue
		}
		if prev.Size != next.Size || prev.ModTime != next.ModTime {
			changes = append(changes, agentchatstore.FileChange{Path: path, Action: "modify", Size: next.Size})
		}
	}
	for path, prev := range before {
		if _, ok := after[path]; !ok {
			changes = append(changes, agentchatstore.FileChange{Path: path, Action: "delete", Size: prev.Size})
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].Path != changes[j].Path {
			return changes[i].Path < changes[j].Path
		}
		return changes[i].Action < changes[j].Action
	})
	return changes
}

// backupBefore 在运行前把可回滚的文件内容复制到快照目录（约数 MB，排除 static/source 大文件）。
func backupBefore(siteDir, beforeDir string) error {
	for _, root := range snapshotRoots {
		srcRoot := filepath.Join(siteDir, filepath.FromSlash(root))
		info, err := os.Stat(srcRoot)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return err
		}
		if !info.IsDir() {
			dst := filepath.Join(beforeDir, filepath.FromSlash(root))
			if err := copyFile(srcRoot, dst); err != nil {
				return err
			}
			continue
		}
		err = filepath.WalkDir(srcRoot, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(siteDir, path)
			if err != nil {
				return err
			}
			relSlash := filepath.ToSlash(rel)
			if isBackupExcluded(relSlash) {
				return nil
			}
			return copyFile(path, filepath.Join(beforeDir, filepath.FromSlash(relSlash)))
		})
		if err != nil {
			return fmt.Errorf("agentchat: 备份 %s: %w", root, err)
		}
	}
	return nil
}

func isBackupExcluded(relSlash string) bool {
	for _, prefix := range backupExcludedPrefixes {
		if strings.HasPrefix(relSlash, prefix) {
			return true
		}
	}
	return false
}

// attachBackups 为变更清单关联运行前备份；有任何被改动的文件不在备份范围内时，
// 返回 rollbackReady=false 与明确原因（该次运行仍可查看，但不能自动回滚）。
func attachBackups(beforeDir string, changes []agentchatstore.FileChange) (bool, string) {
	total := int64(0)
	for index := range changes {
		change := &changes[index]
		if change.Action == "add" {
			continue
		}
		if isBackupExcluded(change.Path) {
			return false, fmt.Sprintf("文件 %s 位于快照排除目录（static/source），无法自动回滚", change.Path)
		}
		backup, err := safeJoin(beforeDir, change.Path)
		if err != nil {
			return false, "文件路径非法：" + change.Path
		}
		if _, statErr := os.Stat(backup); statErr != nil {
			return false, fmt.Sprintf("缺少文件 %s 的运行前备份", change.Path)
		}
		if change.Size > maxSnapshotFileBytes {
			return false, fmt.Sprintf("文件 %s 超过快照单文件上限（20MB）", change.Path)
		}
		if total+change.Size > maxSnapshotTotalBytes {
			return false, "本次改动超过快照总量上限（200MB）"
		}
		total += change.Size
		change.Backup = change.Path
	}
	return true, ""
}

// restoreChanges 按变更清单恢复文件：modify/delete 写回备份内容，add 删除新增文件。
func restoreChanges(siteDir, beforeDir string, changes []agentchatstore.FileChange) (int, error) {
	restored := 0
	for _, change := range changes {
		dest, err := safeJoin(siteDir, change.Path)
		if err != nil {
			return restored, err
		}
		switch change.Action {
		case "add":
			if err := os.Remove(dest); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return restored, fmt.Errorf("agentchat: 删除新增文件 %s: %w", change.Path, err)
			}
			restored++
		case "modify", "delete":
			if strings.TrimSpace(change.Backup) == "" {
				return restored, fmt.Errorf("agentchat: 缺少 %s 的快照备份", change.Path)
			}
			backup, err := safeJoin(beforeDir, change.Backup)
			if err != nil {
				return restored, err
			}
			if err := copyFile(backup, dest); err != nil {
				return restored, fmt.Errorf("agentchat: 恢复 %s: %w", change.Path, err)
			}
			restored++
		}
	}
	return restored, nil
}

// safeJoin 把相对路径拼到 root 下，并拒绝绝对路径、父目录穿越与越界结果。
func safeJoin(root, rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return "", errors.New("agentchat: 路径为空")
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "\\") || hasWindowsDrivePrefix(rel) {
		return "", fmt.Errorf("agentchat: 拒绝绝对路径 %q", rel)
	}
	cleaned := filepath.Clean(filepath.FromSlash(rel))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("agentchat: 拒绝越界路径 %q", rel)
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	targetAbs, err := filepath.Abs(filepath.Join(rootAbs, cleaned))
	if err != nil {
		return "", err
	}
	if targetAbs != rootAbs && !strings.HasPrefix(targetAbs, rootAbs+string(os.PathSeparator)) {
		return "", fmt.Errorf("agentchat: 路径越界 %q", rel)
	}
	return targetAbs, nil
}

// hasWindowsDrivePrefix 在任意平台上都识别盘符路径（如 C:\x），避免跨平台路径校验不一致。
func hasWindowsDrivePrefix(rel string) bool {
	if len(rel) < 2 || rel[1] != ':' {
		return false
	}
	c := rel[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func copyFile(src, dst string) error {
	source, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(dst), ".snapshot-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer func() { _ = os.Remove(tempName) }()
	if _, err := io.Copy(temp, source); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, dst)
}
