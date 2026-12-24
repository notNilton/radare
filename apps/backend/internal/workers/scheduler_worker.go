// Package workers contains background goroutines for external data ingestion.
package workers

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"radare-datarecon/apps/backend/internal/cache"
	"radare-datarecon/apps/backend/internal/models"
	"radare-datarecon/apps/backend/internal/repositories"

	"gorm.io/gorm"
)

// StartSchedulerWorker queries all workspaces with a non-empty schedule_interval
// and spawns a per-workspace goroutine that runs reconciliation on each tick.
// Each goroutine exits cleanly when ctx is cancelled.
func StartSchedulerWorker(ctx context.Context, db *gorm.DB) {
	go func() {
		// Give the rest of the application a moment to initialise before the
		// first workspace scan.
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}

		slog.Info("Scheduler worker started")
		scheduleWorkspaces(ctx, db)
	}()
}

// ParseClosingSchedule maps a workspace schedule_interval string to a closing cadence.
// Supported closing schedules are:
//   - "shift" / "8h"   -> 8-hour shift closing
//   - "daily" / "24h" / "1d" -> 24-hour daily closing
//   - "monthly" / "month"    -> calendar monthly closing
func ParseClosingSchedule(spec string) (ClosingType, time.Duration, bool) {
	switch strings.ToLower(strings.TrimSpace(spec)) {
	case "shift", "8h":
		return ClosingTypeShift, 8 * time.Hour, true
	case "daily", "24h", "1d":
		return ClosingTypeDaily, 24 * time.Hour, true
	case "monthly", "month":
		return ClosingTypeMonthly, 0, true
	default:
		return "", 0, false
	}
}

// ComputeClosingWindow returns the most recently completed [start, end) UTC window
// for the given closingType relative to now.
func ComputeClosingWindow(closingType ClosingType, now time.Time) (time.Time, time.Time) {
	u := now.UTC()
	switch closingType {
	case ClosingTypeShift:
		end := u.Truncate(8 * time.Hour)
		return end.Add(-8 * time.Hour), end
	case ClosingTypeDaily:
		end := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
		return end.AddDate(0, 0, -1), end
	case ClosingTypeMonthly:
		end := time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
		return end.AddDate(0, -1, 0), end
	default:
		return u.Add(-time.Hour), u
	}
}

// NextClosingTick returns the duration until the next closing window boundary after now.
func NextClosingTick(closingType ClosingType, now time.Time) time.Duration {
	u := now.UTC()
	var next time.Time
	switch closingType {
	case ClosingTypeShift:
		next = u.Truncate(8 * time.Hour).Add(8 * time.Hour)
	case ClosingTypeDaily:
		next = time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	case ClosingTypeMonthly:
		next = time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	default:
		next = u.Add(time.Hour)
	}
	d := next.Sub(u)
	if d <= 0 {
		return time.Second
	}
	return d
}

// scheduleWorkspaces fetches all workspaces with a ScheduleInterval set and
// spawns a ticker goroutine for each one.
func scheduleWorkspaces(ctx context.Context, db *gorm.DB) {
	var workspaces []models.Workspace
	if err := db.Where("schedule_interval != '' AND schedule_interval IS NOT NULL").Find(&workspaces).Error; err != nil {
		slog.Warn("Scheduler worker: failed to query scheduled workspaces", "error", err)
		return
	}

	slog.Info("Scheduler worker: found scheduled workspaces", "count", len(workspaces))

	for _, ws := range workspaces {
		ws := ws // capture loop variable
		if closingType, _, ok := ParseClosingSchedule(ws.ScheduleInterval); ok {
			go runScheduledClosing(ctx, db, ws, closingType)
			continue
		}

		dur, err := time.ParseDuration(ws.ScheduleInterval)
		if err != nil {
			slog.Warn("Scheduler worker: invalid schedule_interval, skipping",
				"workspace_id", ws.ID,
				"schedule_interval", ws.ScheduleInterval,
				"error", err,
			)
			continue
		}

		go runScheduledWorkspace(ctx, db, ws, dur)
	}
}

// runScheduledClosing aligns execution to shift (8h), daily (24h), or monthly
// UTC boundaries and enqueues a closing reconciliation task at each boundary.
func runScheduledClosing(ctx context.Context, db *gorm.DB, ws models.Workspace, closingType ClosingType) {
	slog.Info("Scheduler worker: started closing schedule for workspace",
		"workspace_id", ws.ID,
		"closing_type", closingType,
	)

	for {
		waitDur := NextClosingTick(closingType, time.Now().UTC())
		timer := time.NewTimer(waitDur)

		select {
		case <-ctx.Done():
			timer.Stop()
			slog.Info("Scheduler worker: stopping closing schedule for workspace",
				"workspace_id", ws.ID,
				"closing_type", closingType,
			)
			return
		case now := <-timer.C:
			ct := closingType
			runWorkspaceReconciliationWithClosing(ctx, db, ws, &ct, now.UTC())
		}
	}
}

// runScheduledWorkspace ticks at the given interval and enqueues a reconciliation
// task using the latest tag values from Redis.
func runScheduledWorkspace(ctx context.Context, db *gorm.DB, ws models.Workspace, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	slog.Info("Scheduler worker: started ticker for workspace",
		"workspace_id", ws.ID,
		"interval", interval,
	)

	for {
		select {
		case <-ctx.Done():
			slog.Info("Scheduler worker: stopping ticker for workspace", "workspace_id", ws.ID)
			return
		case <-ticker.C:
			runWorkspaceReconciliation(ctx, db, ws)
		}
	}
}

// runWorkspaceReconciliation fetches the latest tag values for the workspace
// and enqueues a reconciliation task.
func runWorkspaceReconciliation(ctx context.Context, db *gorm.DB, ws models.Workspace) {
	runWorkspaceReconciliationWithClosing(ctx, db, ws, nil, time.Now().UTC())
}

func runWorkspaceReconciliationWithClosing(ctx context.Context, db *gorm.DB, ws models.Workspace, closingType *ClosingType, now time.Time) {
	// Fetch all tags for this tenant.
	tagRepo := repositories.NewTagRepository(db)
	tags, err := tagRepo.ListByTenant(ws.TenantID)
	if err != nil {
		slog.Warn("Scheduler: failed to fetch tags", "workspace_id", ws.ID, "error", err)
		return
	}

	if len(tags) == 0 {
		slog.Debug("Scheduler: no tags for workspace", "workspace_id", ws.ID)
		return
	}

	// Gather current measurements from Redis.
	measurements := make([]float64, 0, len(tags))
	tagNames := make([]string, 0, len(tags))

	for _, tag := range tags {
		val, ok := cache.GetTagValue(ctx, tag.ID)
		if !ok {
			// Skip tags without a current value.
			continue
		}
		measurements = append(measurements, val)
		tagNames = append(tagNames, tag.Name)
	}

	if len(measurements) == 0 {
		slog.Debug("Scheduler: no cached values for workspace tags", "workspace_id", ws.ID)
		return
	}

	// Build default tolerances (5%) and a simple conservation constraint
	// (sum of all = sum of all, i.e. identity row — serves as a no-op placeholder
	// when the workspace data does not supply explicit constraints).
	tolerances := make([]float64, len(measurements))
	for i := range tolerances {
		tolerances[i] = 0.05
	}

	// Default single constraint: sum of measurements == 0 (identity placeholder).
	constraint := make([]float64, len(measurements))
	for i := range constraint {
		constraint[i] = 1.0
	}
	constraints := [][]float64{constraint}

	wsID := ws.ID
	tenantID := ws.TenantID

	task := ReconciliationTask{
		Measurements: measurements,
		Tolerances:   tolerances,
		Constraints:  constraints,
		TagNames:     tagNames,
		UserID:       ws.OwnerID,
		TenantID:     &tenantID,
		WorkspaceID:  &wsID,
	}
	if closingType != nil {
		ct := *closingType
		start, end := ComputeClosingWindow(ct, now)
		task.ClosingType = &ct
		task.WindowStart = &start
		task.WindowEnd = &end
	}

	EnqueueReconciliation(task)

	slog.Info("Scheduler: enqueued reconciliation for workspace",
		"workspace_id", ws.ID,
		"measurements", len(measurements),
		"closing_type", closingType,
	)
}
