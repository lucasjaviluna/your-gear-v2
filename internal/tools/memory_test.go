package tools

import "testing"

func TestYTKStorageIsNotAWorkspaceToolTarget(t *testing.T) {
	for _, path := range []string{".ytk-memory.json", ".ytk-memory/ytk-memory.sqlite", "sub/.YTK-MEMORY/backup.sqlite"} {
		if localPath(path) == nil {
			t.Errorf("allowed private YTK path %q", path)
		}
	}
}
