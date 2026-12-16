package gitops

import (
	"fmt"
	"io"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

func GetFileContentFromCommit(repoPath string, commitHash string, filePath string) ([]byte, error) {
	r, err := git.PlainOpen(repoPath)
	if err != nil {
		return nil, fmt.Errorf("error opening repository: %w", err)
	}

	hash := plumbing.NewHash(commitHash)
	commit, err := r.CommitObject(hash)
	if err != nil {
		return nil, fmt.Errorf("error getting commit object for hash %s: %w", commitHash, err)
	}

	tree, err := commit.Tree()
	if err != nil {
		return nil, fmt.Errorf("error getting commit tree: %w", err)
	}

	fileEntry, err := tree.FindEntry(filePath)
	if err != nil {
		return nil, fmt.Errorf("error finding file entry %s in commit: %w", filePath, err)
	}

	blob, err := r.BlobObject(fileEntry.Hash)
	if err != nil {
		return nil, fmt.Errorf("error getting blob object for hash %s: %w", fileEntry.Hash, err)
	}

	reader, err := blob.Reader()
	if err != nil {
		return nil, fmt.Errorf("error getting blob reader: %w", err)
	}
	defer reader.Close()

	content, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("error reading file content: %w", err)
	}

	return content, nil
}
