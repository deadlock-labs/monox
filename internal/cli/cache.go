// Package cli provides the cache command for monox.
package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/deadlock-labs/monox/internal/cache"
	"github.com/deadlock-labs/monox/internal/workspace"
	"github.com/spf13/cobra"
)

var cacheCmd = &cobra.Command{
	Use:   "cache",
	Short: "Manage the build cache",
	Long: `Manage the monox build cache.

Subcommands:
  stats   Show cache statistics
  clean   Clear the cache
  prune   Remove old cache entries`,
}

var cacheStatsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Show cache statistics",
	RunE:  runCacheStats,
}

var cacheCleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Clear all cached data",
	RunE:  runCacheClean,
}

var cachePruneCmd = &cobra.Command{
	Use:   "prune",
	Short: "Remove old cache entries",
	RunE:  runCachePrune,
}

var (
	pruneMaxAge string
)

func init() {
	cacheCmd.AddCommand(cacheStatsCmd)
	cacheCmd.AddCommand(cacheCleanCmd)
	cacheCmd.AddCommand(cachePruneCmd)

	cachePruneCmd.Flags().StringVar(&pruneMaxAge, "max-age", "7d", "Remove entries older than this (e.g., 7d, 24h)")
}

func runCacheStats(cmd *cobra.Command, args []string) error {
	ws, err := workspace.Discover(GetWorkspaceRoot())
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	if !ws.Config.Cache.Local.Enabled {
		fmt.Println("Local cache is not enabled")
		return nil
	}

	localCache, err := cache.NewLocalCache(ws.Config.Cache.Local.Path, ws.Root)
	if err != nil {
		return fmt.Errorf("failed to open cache: %w", err)
	}
	defer localCache.Close()

	stats, err := localCache.GetStats()
	if err != nil {
		return fmt.Errorf("failed to get cache stats: %w", err)
	}

	titleStyle := lipgloss.NewStyle().Bold(true)
	valueStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("12"))

	fmt.Println(titleStyle.Render("Cache Statistics"))
	fmt.Println()
	fmt.Printf("  Entries: %s\n", valueStyle.Render(fmt.Sprintf("%d", stats.Entries)))
	fmt.Printf("  Size:    %s\n", valueStyle.Render(formatBytes(stats.Size)))

	if !stats.OldestTime.IsZero() {
		fmt.Printf("  Oldest:  %s\n", valueStyle.Render(stats.OldestTime.Format(time.RFC3339)))
	}
	if !stats.NewestTime.IsZero() {
		fmt.Printf("  Newest:  %s\n", valueStyle.Render(stats.NewestTime.Format(time.RFC3339)))
	}

	return nil
}

func runCacheClean(cmd *cobra.Command, args []string) error {
	ws, err := workspace.Discover(GetWorkspaceRoot())
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	localCache, err := cache.NewLocalCache(ws.Config.Cache.Local.Path, ws.Root)
	if err != nil {
		return fmt.Errorf("failed to open cache: %w", err)
	}

	stats, _ := localCache.GetStats()
	entriesBefore := 0
	if stats != nil {
		entriesBefore = stats.Entries
	}
	localCache.Close()

	ctx := context.Background()
	localCache, _ = cache.NewLocalCache(ws.Config.Cache.Local.Path, ws.Root)
	pruned, err := localCache.Prune(ctx, 0, 0)
	if err != nil {
		return fmt.Errorf("failed to clean cache: %w", err)
	}

	successStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	fmt.Printf("%s Removed %d cache entries\n", successStyle.Render("✓"), pruned)

	if entriesBefore > 0 && pruned < entriesBefore {
		fmt.Printf("  Note: Some entries may remain. Use 'rm -rf %s' to fully clear.\n", ws.Config.Cache.Local.Path)
	}

	return nil
}

func runCachePrune(cmd *cobra.Command, args []string) error {
	ws, err := workspace.Discover(GetWorkspaceRoot())
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	maxAge, err := parseDuration(pruneMaxAge)
	if err != nil {
		return fmt.Errorf("invalid max-age: %w", err)
	}

	localCache, err := cache.NewLocalCache(ws.Config.Cache.Local.Path, ws.Root)
	if err != nil {
		return fmt.Errorf("failed to open cache: %w", err)
	}
	defer localCache.Close()

	ctx := context.Background()
	pruned, err := localCache.Prune(ctx, maxAge, 0)
	if err != nil {
		return fmt.Errorf("failed to prune cache: %w", err)
	}

	successStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	fmt.Printf("%s Pruned %d cache entries older than %s\n", successStyle.Render("✓"), pruned, pruneMaxAge)

	return nil
}

func formatBytes(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)

	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/GB)
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/MB)
	case bytes >= KB:
		return fmt.Sprintf("%.2f KB", float64(bytes)/KB)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func parseDuration(s string) (time.Duration, error) {
	if len(s) == 0 {
		return 0, fmt.Errorf("empty duration")
	}

	lastChar := s[len(s)-1]
	if lastChar == 'd' {
		days := s[:len(s)-1]
		var n int
		if _, err := fmt.Sscanf(days, "%d", &n); err != nil {
			return 0, err
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}

	return time.ParseDuration(s)
}
