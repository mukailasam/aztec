package git

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Repo represents a git repository
type Repo struct {
	repo *git.Repository
	path string
}

// DiffStats contains statistics about changes
type DiffStats struct {
	FilesChanged int
	Insertions   int
	Deletions    int
}

// CommitInfo contains information about a commit
type CommitInfo struct {
	Hash      string
	Message   string
	Author    string
	Email     string
	Timestamp time.Time
}

// BranchInfo contains information about a branch
type BranchInfo struct {
	Name       string
	IsCurrent  bool
	IsRemote   bool
	CommitHash string
}

// StatusEntry represents a file in the git status
type StatusEntry struct {
	Path   string
	Staged bool
	Change string // A=Added, M=Modified, D=Deleted, R=Renamed, U=Untracked
}

// Open opens a git repository
func Open(path string) (*Repo, error) {
	if path == "" {
		var err error
		path, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}

	// Find git root
	gitRoot, err := findGitRoot(path)
	if err != nil {
		return nil, fmt.Errorf("not a git repository: %w", err)
	}

	repo, err := git.PlainOpen(gitRoot)
	if err != nil {
		return nil, err
	}

	return &Repo{
		repo: repo,
		path: gitRoot,
	}, nil
}

// findGitRoot finds the root of the git repository
func findGitRoot(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}

	for {
		gitDir := filepath.Join(absPath, ".git")
		if _, err := os.Stat(gitDir); err == nil {
			return absPath, nil
		}

		parent := filepath.Dir(absPath)
		if parent == absPath {
			return "", fmt.Errorf("git repository not found")
		}
		absPath = parent
	}
}

// GetStatus returns the current git status
func (r *Repo) GetStatus() ([]StatusEntry, error) {
	worktree, err := r.repo.Worktree()
	if err != nil {
		return nil, err
	}

	status, err := worktree.Status()
	if err != nil {
		return nil, err
	}

	var entries []StatusEntry
	for path, fileStatus := range status {
		entry := StatusEntry{
			Path: path,
		}

		if fileStatus.Staging != git.Unmodified {
			entry.Staged = true
			entry.Change = getChangeType(fileStatus.Staging)
		} else {
			entry.Staged = false
			entry.Change = getChangeType(fileStatus.Worktree)
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

// getChangeType converts git status to string
func getChangeType(status git.StatusCode) string {
	switch status {
	case git.Untracked:
		return "U"
	case git.Added:
		return "A"
	case git.Modified:
		return "M"
	case git.Deleted:
		return "D"
	case git.Renamed:
		return "R"
	case git.Copied:
		return "C"
	case git.UpdatedButUnmerged:
		return "U"
	default:
		return "?"
	}
}

// GetDiff returns the diff for staged or working directory changes
func (r *Repo) GetDiff(path string) (string, error) {
	worktree, err := r.repo.Worktree()
	if err != nil {
		return "", err
	}

	// Get current head
	head, err := r.repo.Head()
	if err != nil {
		// No commits yet
		return r.getUnstagedDiff(worktree, path)
	}

	headCommit, err := r.repo.CommitObject(head.Hash())
	if err != nil {
		return "", err
	}

	// Get file diff
	if path != "" {
		return r.getFileDiff(headCommit, worktree, path)
	}

	return r.getFullDiff(headCommit, worktree)
}

func (r *Repo) getUnstagedDiff(worktree *git.Worktree, path string) (string, error) {
	if path != "" {
		file, err := worktree.Filesystem.Open(path)
		if err != nil {
			return "", err
		}
		content, err := io.ReadAll(file)
		if err != nil {
			return "", err
		}
		return string(content), nil
	}
	return "No commits yet", nil
}

func (r *Repo) getFileDiff(commit *object.Commit, worktree *git.Worktree, path string) (string, error) {
	// Get file from commit
	file, err := commit.File(path)
	if err != nil {
		// File doesn't exist in commit - it's new
		return "New file", nil
	}

	oldContent, err := file.Contents()
	if err != nil {
		return "", err
	}

	// Get current content
	currentFile, err := worktree.Filesystem.Open(path)
	if err != nil {
		return "File deleted", nil
	}
	newContent, err := io.ReadAll(currentFile)
	if err != nil {
		return "", err
	}

	// Simple diff
	if oldContent == string(newContent) {
		return "No changes", nil
	}

	return createSimpleDiff(oldContent, string(newContent), path), nil
}

func (r *Repo) getFullDiff(commit *object.Commit, worktree *git.Worktree) (string, error) {
	var sb strings.Builder

	tree, err := commit.Tree()
	if err != nil {
		return "", err
	}

	err = tree.Files().ForEach(func(f *object.File) error {
		diff, err := r.getFileDiff(commit, worktree, f.Name)
		if err != nil {
			return nil // Skip errors
		}
		if diff != "No changes" {
			sb.WriteString(fmt.Sprintf("=== %s ===\n%s\n\n", f.Name, diff))
		}
		return nil
	})

	return sb.String(), err
}

// createSimpleDiff creates a simple unified diff
func createSimpleDiff(old, new, path string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("diff --git a/%s b/%s\n", path, path))

	oldLines := strings.Split(old, "\n")
	newLines := strings.Split(new, "\n")

	sb.WriteString("--- a/" + path + "\n")
	sb.WriteString("+++ b/" + path + "\n")

	// Simple line-by-line diff
	for i, line := range oldLines {
		if i >= len(newLines) || line != newLines[i] {
			sb.WriteString(fmt.Sprintf("-%s\n", line))
		}
	}

	for i, line := range newLines {
		if i >= len(oldLines) || line != oldLines[i] {
			sb.WriteString(fmt.Sprintf("+%s\n", line))
		}
	}

	return sb.String()
}

// GetDiffStats returns statistics about changes
func (r *Repo) GetDiffStats() (*DiffStats, error) {
	worktree, err := r.repo.Worktree()
	if err != nil {
		return nil, err
	}

	status, err := worktree.Status()
	if err != nil {
		return nil, err
	}

	stats := &DiffStats{}
	for path, fileStatus := range status {
		if fileStatus.Staging != git.Unmodified || fileStatus.Worktree != git.Unmodified {
			stats.FilesChanged++

			// Count lines (simplified)
			file, err := worktree.Filesystem.Open(path)
			if err != nil {
				continue
			}
			content, err := io.ReadAll(file)
			if err != nil {
				continue
			}

			lines := strings.Split(string(content), "\n")
			stats.Insertions += len(lines)
		}
	}

	return stats, nil
}

// GetCurrentBranch returns the current branch name
func (r *Repo) GetCurrentBranch() (string, error) {
	head, err := r.repo.Head()
	if err != nil {
		return "HEAD (no branch)", nil
	}
	return head.Name().Short(), nil
}

// GetBranches returns all branches
func (r *Repo) GetBranches() ([]BranchInfo, error) {
	branches, err := r.repo.Branches()
	if err != nil {
		return nil, err
	}

	var result []BranchInfo
	currentBranch, _ := r.GetCurrentBranch()

	err = branches.ForEach(func(ref *plumbing.Reference) error {
		name := ref.Name().Short()
		branch := BranchInfo{
			Name:       name,
			IsCurrent:  name == currentBranch,
			IsRemote:   ref.Name().IsRemote(),
			CommitHash: ref.Hash().String(),
		}
		result = append(result, branch)
		return nil
	})

	return result, err
}

// CreateBranch creates a new branch
func (r *Repo) CreateBranch(name string) error {
	head, err := r.repo.Head()
	if err != nil {
		return err
	}

	ref := plumbing.NewHashReference(plumbing.NewBranchReferenceName(name), head.Hash())
	return r.repo.Storer.SetReference(ref)
}

// CheckoutBranch switches to a branch
func (r *Repo) CheckoutBranch(name string) error {
	worktree, err := r.repo.Worktree()
	if err != nil {
		return err
	}

	return worktree.Checkout(&git.CheckoutOptions{
		Branch: plumbing.NewBranchReferenceName(name),
	})
}

// Commit creates a new commit
func (r *Repo) Commit(message string, all bool) (string, error) {
	worktree, err := r.repo.Worktree()
	if err != nil {
		return "", err
	}

	if all {
		_, err = worktree.Add(".")
		if err != nil {
			return "", err
		}
	}

	hash, err := worktree.Commit(message, &git.CommitOptions{
		Author: &object.Signature{
			Name:  getGitConfig("user.name"),
			Email: getGitConfig("user.email"),
			When:  time.Now(),
		},
	})

	if err != nil {
		return "", err
	}

	return hash.String(), nil
}

// Add stages files
func (r *Repo) Add(paths ...string) error {
	worktree, err := r.repo.Worktree()
	if err != nil {
		return err
	}

	if len(paths) == 0 {
		_, err = worktree.Add(".")
		return err
	}

	for _, path := range paths {
		_, err = worktree.Add(path)
		if err != nil {
			return err
		}
	}

	return nil
}

// getGitConfig gets a git config value (simplified)
func getGitConfig(key string) string {
	// In a real implementation, this would read from git config
	// For now, use environment variables or defaults
	switch key {
	case "user.name":
		if name := os.Getenv("GIT_AUTHOR_NAME"); name != "" {
			return name
		}
		return "Aztec User"
	case "user.email":
		if email := os.Getenv("GIT_AUTHOR_EMAIL"); email != "" {
			return email
		}
		return "aztec@local.dev"
	default:
		return ""
	}
}

// GetRecentCommits returns recent commits
func (r *Repo) GetRecentCommits(count int) ([]CommitInfo, error) {
	head, err := r.repo.Head()
	if err != nil {
		return nil, err
	}

	commitIter, err := r.repo.Log(&git.LogOptions{
		From:  head.Hash(),
		Order: git.LogOrderCommitterTime,
	})
	if err != nil {
		return nil, err
	}

	var commits []CommitInfo
	err = commitIter.ForEach(func(c *object.Commit) error {
		if len(commits) >= count {
			return fmt.Errorf("done")
		}

		commits = append(commits, CommitInfo{
			Hash:      c.Hash.String(),
			Message:   c.Message,
			Author:    c.Author.Name,
			Email:     c.Author.Email,
			Timestamp: c.Author.When,
		})
		return nil
	})

	if err != nil && err.Error() != "done" {
		return nil, err
	}

	return commits, nil
}

// IsGitRepo checks if a directory is a git repository
func IsGitRepo(path string) bool {
	_, err := Open(path)
	return err == nil
}
