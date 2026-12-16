package cmd_test

import (
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/cli/cli/v2/pkg/iostreams"
	"github.com/spf13/cobra"
	danglingcmd "github.com/srz-zumix/gh-diet-kit/cmd/dangling"
	lfscmd "github.com/srz-zumix/gh-diet-kit/cmd/lfs"
	assetscmd "github.com/srz-zumix/gh-diet-kit/cmd/pr/assets"
	treecmd "github.com/srz-zumix/gh-diet-kit/cmd/tree"
	"github.com/srz-zumix/gh-diet-kit/pkg/dangling"
	"github.com/srz-zumix/gh-diet-kit/pkg/lfs"
	"github.com/srz-zumix/gh-diet-kit/pkg/pr/assets"
	"github.com/srz-zumix/gh-diet-kit/pkg/tree"
	"github.com/srz-zumix/go-gh-extension/pkg/render"
)

func TestReportFormatFlags(t *testing.T) {
	for _, report := range []struct {
		name        string
		newCommand  func() *cobra.Command
		allowsSARIF bool
	}{
		{"dangling blobs", danglingcmd.NewBlobsCmd, false},
		{"dangling branches", danglingcmd.NewBranchesCmd, false},
		{"dangling commits", danglingcmd.NewCommitsCmd, false},
		{"dangling local", danglingcmd.NewLocalCmd, false},
		{"lfs detect", lfscmd.NewDetectCmd, true},
		{"lfs estimate", lfscmd.NewEstimateCmd, false},
		{"pr assets list", assetscmd.NewListCmd, false},
		{"tree detect", treecmd.NewDetectCmd, false},
	} {
		t.Run(report.name, func(t *testing.T) {
			for _, tt := range []struct {
				name string
				args []string
				fail bool
			}{
				{"default", nil, false},
				{"markdown", []string{"--format", "markdown"}, false},
				{"alias", []string{"--format", "md"}, false},
				{"json with jq", []string{"--format", "json", "--jq", "."}, false},
				{"json with template", []string{"--format", "json", "--template", "{{.}}"}, false},
				{"markdown with jq", []string{"--format", "markdown", "--jq", "."}, true},
				{"markdown with template", []string{"--format", "markdown", "--template", "{{.}}"}, true},
				{"sarif", []string{"--format", "sarif"}, !report.allowsSARIF},
			} {
				t.Run(tt.name, func(t *testing.T) {
					cmd := report.newCommand()
					cmd.SetArgs(tt.args)
					cmd.SetOut(io.Discard)
					cmd.SetErr(io.Discard)
					cmd.RunE = func(*cobra.Command, []string) error { return nil }
					if err := cmd.Execute(); (err != nil) != tt.fail {
						t.Fatalf("Execute(%v) = %v, want failure: %v", tt.args, err, tt.fail)
					}
				})
			}
		})
	}
}

func TestMarkdownReports(t *testing.T) {
	options := render.RendererOptions{Format: render.FormatMarkdown}
	danglingRenderer := dangling.NewRenderer(options)
	lfsRenderer := lfs.NewRenderer(options)
	assetsRenderer := assets.NewRenderer(options)
	treeRenderer := tree.NewRenderer(options)
	delimiter := regexp.MustCompile(`(?m)^\|[ :|-]+-[ :|-]+\|$`)
	for _, report := range []struct {
		name   string
		r      *render.Renderer
		write  func() error
		expect []string
	}{
		{"dangling", danglingRenderer.Renderer, func() error {
			return danglingRenderer.RenderDanglingCommits([]*dangling.DanglingCommit{{SHA: "abc", Message: "fix | test"}}, []string{"SHA", "MESSAGE"})
		}, []string{"MESSAGE", `fix \| test`}},
		{"lfs", lfsRenderer.Renderer, func() error {
			return lfsRenderer.RenderLFSSavingEstimates([]*lfs.LFSSavingEstimate{{Path: "large.bin"}}, &lfs.LFSMigrationSummary{CandidateCount: 1}, nil)
		}, []string{`ESTIMATED\_SAVING`, "large.bin", "\n\nSummary:\n\n- Candidates: 1\n"}},
		{"pr assets", assetsRenderer.Renderer, func() error {
			return assetsRenderer.RenderPRAssets([]*assets.PRAsset{{Filename: "screen.png"}}, []string{"FILENAME"})
		}, []string{"FILENAME", "screen.png"}},
		{"tree", treeRenderer.Renderer, func() error {
			return treeRenderer.RenderTreeDirectoryInfo(&tree.TreeAnalysisResult{Dirs: []*tree.TreeDirectoryInfo{{Path: "src"}}, TotalDirs: 1, MaxDepth: 1}, nil)
		}, []string{`ENTRY\_COUNT`, "src", "\n\n- Total: 1 dirs", "\n- Max depth: 1\n"}},
	} {
		t.Run(report.name, func(t *testing.T) {
			streams, _, out, _ := iostreams.Test()
			report.r.IO = streams
			if err := report.write(); err != nil {
				t.Fatal(err)
			}
			got := out.String()
			if !delimiter.MatchString(got) {
				t.Errorf("missing Markdown table delimiter in:\n%s", got)
			}
			for _, want := range report.expect {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in:\n%s", want, got)
				}
			}
		})
	}
}
