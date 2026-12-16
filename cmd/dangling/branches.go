package dangling

import (
	"fmt"
	"strings"

	"github.com/cli/cli/v2/pkg/cmdutil"
	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"
	"github.com/srz-zumix/gh-diet-kit/pkg/dangling"
	"github.com/srz-zumix/go-gh-extension/pkg/cmdflags"
	"github.com/srz-zumix/go-gh-extension/pkg/logger"
	"github.com/srz-zumix/go-gh-extension/pkg/parser"
	"github.com/srz-zumix/go-gh-extension/pkg/render"
)

// NewBranchesCmd returns the cobra.Command for the dangling branches subcommand.
// It lists branches that have no associated pull request and reports the blob
// size that would be freed by deleting those branches.
func NewBranchesCmd() *cobra.Command {
	var repoFlag string
	var sortFlag string
	var orderFlag string
	var maxBranchesFlag int
	var maxCommitsFlag int
	var noCacheFlag bool
	var clearCacheFlag bool
	var noBlobSizeFlag bool
	var renderOptions render.RendererOptions

	cmd := &cobra.Command{
		Use:   "branches",
		Short: "List unprotected branches with no associated pull request and their unique blob sizes",
		Args:  cobra.NoArgs,
		Long: `List unprotected branches that have no associated pull request (open, closed,
or merged), and calculate the total size of blobs introduced by commits unique
to each branch.

Protected branches and the default branch are always excluded from results.

A commit is considered unique to a branch when it is not present in any other
no-PR branch's commit history (commits ahead of the default branch). Commits
shared with branches that have an associated pull request are not considered
because those branches are excluded from the scan. UNIQUE_SIZE is the sum of
blob sizes from the diffs of those unique commits, with blob SHAs deduplicated
across commits — an approximation of the space that could be freed by deleting
the branch.

Output fields: BRANCH, COMMIT_SHA, AHEAD_COUNT, AUTHOR, UNIQUE_SIZE`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			repo, err := parser.Repository(parser.RepositoryInput(repoFlag))
			if err != nil {
				return fmt.Errorf("failed to determine repository: %w", err)
			}

			g, err := dangling.NewGitHubClientWithRepo(repo)
			if err != nil {
				return fmt.Errorf("failed to create GitHub client: %w", err)
			}

			logger.Info("searching for branches without pull requests")
			opts := dangling.BranchesOptions{
				MaxBranches:      maxBranchesFlag,
				MaxUniqueCommits: maxCommitsFlag,
				NoCache:          noCacheFlag,
				ClearCache:       clearCacheFlag,
				NoBlobSize:       noBlobSizeFlag,
			}
			branches, err := dangling.FindBranchesWithoutPR(ctx, g, repo, opts)
			if err != nil {
				return fmt.Errorf("failed to find branches without pull requests: %w", err)
			}

			var totalSize uint64
			for _, b := range branches {
				if b.UniqueBlobSize != nil {
					totalSize += *b.UniqueBlobSize
				}
			}
			logger.Info("no-PR branch scan complete", "found", len(branches), "total_unique_size", humanize.Bytes(totalSize))

			if sortFlag != "" {
				desc := strings.EqualFold(orderFlag, "desc")
				if err := dangling.SortNoPRBranchesBy(branches, sortFlag, desc); err != nil {
					return fmt.Errorf("failed to sort branches: %w", err)
				}
			}

			r := dangling.NewRenderer(renderOptions)
			return r.RenderNoPRBranches(branches, nil)
		},
	}

	f := cmd.Flags()
	f.StringVarP(&repoFlag, "repo", "R", "", "Repository in \"[HOST/]OWNER/REPO\" format (default: current repository)")
	f.IntVar(&maxBranchesFlag, "max-branches", 0, "Maximum number of no-PR branches for which blob sizes are computed (0 = unlimited)")
	f.IntVar(&maxCommitsFlag, "max-commits", 0, "Maximum number of unique commits fetched per branch for blob size computation (0 = unlimited)")
	f.BoolVar(&noCacheFlag, "no-cache", false, "Disable the per-commit blob cache")
	f.BoolVar(&clearCacheFlag, "clear-cache", false, "Clear the commit blob cache before starting")
	f.BoolVar(&noBlobSizeFlag, "no-blob-size", false, "Skip blob size computation; UNIQUE_SIZE will be empty in output (reduces API calls significantly)")
	cmdutil.StringEnumFlag(cmd, &sortFlag, "sort", "", "", []string{"branch", "ahead_count", "unique_size"}, "Sort by field")
	cmdutil.StringEnumFlag(cmd, &orderFlag, "order", "", "asc", []string{"asc", "desc"}, "Sort order")
	cmdflags.AddRendererFormatFlags(cmd, &renderOptions)
	return cmd
}
